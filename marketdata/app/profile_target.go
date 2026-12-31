package app

// WHY this file owns the identity of a durable profile target. A format
// name alone ("parquet") never identifies a stored dataset: provider,
// capability, series, interval, profile parameters and field schema all
// belong to the target key (plan infokarte-profilbestand §1). A stock
// query or load against a different key must never hit another profile's
// data, and must never silently fall back to the default parquet catalog.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

const (
	ProfileParquet = "parquet"
	ProfileNewCSV  = "new-csv"
)

// WHY ml-parquet is an A6 dataset-specific ML-example format (feature bars,
// labels, splits), not a general infocard download profile. The infocard
// offers only the two market-data profiles; outputs.DatasetProfiles and
// A6 export/curate are intentionally unchanged (plan §1, other views intact).
var InfocardProfiles = map[string]bool{ProfileParquet: true, ProfileNewCSV: true}

// ProfileTarget is the unique durable identity of an infocard profile.
// WHY Range is excluded: publications carry their own half-open [start,end)
// span so overlapping exports merge by dataset key instead of being
// isolated by the currently selected window.
type ProfileTarget struct {
	ProviderID    string   `json:"providerId"`
	CapabilityID  string   `json:"capabilityId"`
	SeriesID      string   `json:"seriesId"`
	Interval      string   `json:"interval"`
	Profile       string   `json:"profile"`
	ProfileParams string   `json:"profileParams,omitempty"`
	FieldSchema   []string `json:"fieldSchema"`
}

// Key hashes the canonical target identity. WHY hash: stable opaque key
// for SQLite publications and load-bound signatures, independent of
// publication order and physical artifact hashes.
func (t ProfileTarget) Key() string {
	fields := append([]string(nil), t.FieldSchema...)
	sort.Strings(fields)
	canon, _ := json.Marshal([]any{
		t.ProviderID, t.CapabilityID, t.SeriesID, t.Interval,
		t.Profile, t.ProfileParams, fields,
	})
	sum := sha256.Sum256(canon)
	return hex.EncodeToString(sum[:])
}

// ProfileFieldRule describes one field's storability in a profile.
// WHY separate from the adapter catalog: a product may offer a field
// while a profile cannot store it; the UI shows the concrete reason at
// the affected field instead of silently dropping it on write.
type ProfileFieldRule struct {
	Field   string `json:"field"`
	Storable bool  `json:"storable"`
	Reason   string `json:"reason,omitempty"`
	Unit     string `json:"unit,omitempty"`
}

var barFieldUnits = map[string]string{
	"openTime": "UTC", "seriesId": "ID",
	"open": "quote", "high": "quote", "low": "quote", "close": "quote",
	"volume": "base", "turnover": "quote",
}

// ProfileFieldRules returns the storage rules for an infocard profile.
// WHY both profiles share openTime/seriesId plus the six bar fields;
// other columns are rejected by the target resolver, never silently dropped.
func ProfileFieldRules(profile string) []ProfileFieldRule {
	fields := []string{"openTime", "seriesId", "open", "high", "low", "close", "volume", "turnover"}
	out := make([]ProfileFieldRule, 0, len(fields))
	for _, f := range fields {
		rule := ProfileFieldRule{Field: f, Storable: true, Unit: barFieldUnits[f]}
		if !InfocardProfiles[profile] {
			rule.Storable = false
			rule.Reason = "unbekanntes Profil: " + profile
		}
		out = append(out, rule)
	}
	return out
}

// ProfileFieldRuleFor resolves one field rule for a profile.
func ProfileFieldRuleFor(profile, field string) (ProfileFieldRule, bool) {
	for _, r := range ProfileFieldRules(profile) {
		if r.Field == field {
			return r, true
		}
	}
	return ProfileFieldRule{Field: field, Storable: false,
		Reason: fmt.Sprintf("Feld %q ist im Profil %q nicht definiert", field, profile)}, false
}

// ProfileTargetParams carries the request binding for stock/load.
type ProfileTargetParams struct {
	SeriesID      string
	ProviderID    string
	CapabilityID  string
	Profile       string
	ProfileParams string
	FieldIDs      []string
}

// ResolveProfileTarget binds the requested series to an authorized
// provider/capability, interval and field schema. WHY fail-closed: an
// unbound series never inherits Bybit or the parquet profile by default;
// the caller gets the concrete reason instead of a wrong stock.
func (s *Service) ResolveProfileTarget(p ProfileTargetParams) (ProfileTarget, string) {
	if !InfocardProfiles[p.Profile] {
		return ProfileTarget{}, fmt.Sprintf("Profil %q wird nicht unterstützt", p.Profile)
	}
	if strings.TrimSpace(p.SeriesID) == "" {
		return ProfileTarget{}, "Serie fehlt"
	}
	prov, capID := p.ProviderID, p.CapabilityID
	if prov == "" || capID == "" {
		if bp, ok := s.Coverage.(InstrumentBindingPort); ok {
			if boundProv, boundCap, bound := bp.InstrumentBinding(p.SeriesID); bound {
				if prov == "" {
					prov = boundProv
				}
				if capID == "" {
					capID = boundCap
				}
			}
		}
	}
	if prov == "" || capID == "" {
		return ProfileTarget{}, fmt.Sprintf(
			"Serie %s hat keine Provider-/Capability-Bindung; Anbieter und Datenreihe müssen explizit angegeben werden",
			p.SeriesID)
	}
	if s.Providers != nil {
		desc, ok := s.Providers.Descriptor(capID)
		if !ok || desc.ProviderID != prov {
			return ProfileTarget{}, fmt.Sprintf("Capability %q gehört nicht zu Anbieter %q", capID, prov)
		}
		if !desc.PipelineEnabled {
			return ProfileTarget{}, fmt.Sprintf("Capability %q hat keine aktive Datenpipeline (%s)", capID, desc.DisabledReason)
		}
	}
	interval := s.intervalForCapability(capID)
	if interval == "" {
		return ProfileTarget{}, fmt.Sprintf("Intervall für Capability %q ist nicht bestimmt", capID)
	}
	fields := normalizeTargetFields(p.Profile, p.FieldIDs)
	if len(fields) < 2 {
		return ProfileTarget{}, "Mindestens openTime und seriesId sind erforderlich"
	}
	for _, f := range fields {
		if rule, ok := ProfileFieldRuleFor(p.Profile, f); !ok || !rule.Storable {
			return ProfileTarget{}, rule.Reason
		}
	}
	return ProfileTarget{
		ProviderID: prov, CapabilityID: capID, SeriesID: p.SeriesID,
		Interval: interval, Profile: p.Profile, ProfileParams: p.ProfileParams,
		FieldSchema: fields,
	}, ""
}

func (s *Service) intervalForCapability(capID string) string {
	if s.Providers != nil {
		if d, ok := s.Providers.Descriptor(capID); ok && d.Raster != "" {
			if _, err := domain.ParseInterval(d.Raster); err == nil {
				return d.Raster
			}
		}
	}
	// WHY legacy capabilities without a registry descriptor declare the
	// raster in their ID suffix (.pt1m); unknown IDs stay unbound.
	if strings.HasSuffix(capID, ".pt1m") {
		return string(domain.IntervalPT1M)
	}
	return ""
}

// normalizeTargetFields keeps the canonical field order and enforces the
// required dataset keys. WHY sorted: the target key must be identical for
// two requests selecting the same field set in a different order.
func normalizeTargetFields(profile string, raw []string) []string {
	seen := map[string]bool{"openTime": true, "seriesId": true}
	for _, f := range raw {
		if f == "" {
			continue
		}
		if rule, ok := ProfileFieldRuleFor(profile, f); ok && rule.Storable {
			seen[f] = true
		}
	}
	out := make([]string, 0, len(seen))
	for f := range seen {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}
