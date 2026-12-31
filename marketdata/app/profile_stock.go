package app

// WHY this file implements profile_stock_get (plan infokarte-profilbestand
// §1/§3): the single backend read that binds an instrument to its exact
// profile target and reports only readable, successfully stored results
// of that target — never fetch jobs, raw snapshots, export plans or hits
// from another profile.

import (
	"fmt"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// ProfileStockPort is the durable target→artifact read/write port.
// WHY at the consumer: storage remains replaceable; app never touches
// CAS paths or SQLite directly.
type ProfileStockPort interface {
	ListProfilePublications(targetKey string) ([]ProfilePublication, error)
	SaveProfilePublication(p ProfilePublication) error
	ReadProfileRows(profile, artifactHash string, order int64) ([]ProfileRow, error)
}

func (s *Service) handleProfileStockGet(actor Actor, params map[string]any) (any, *domain.AppError) {
	if s.ProfileStock == nil {
		return nil, domain.Unavailable("profile_stock_get (no profile publication store configured)")
	}
	r, aerr := paramRange(params)
	if aerr != nil {
		return nil, aerr
	}
	fields := paramStringList(params, "fieldIds")
	if len(fields) == 0 {
		// WHY voller angebotener Katalog als Default: Stock-Read und
		// Ladeaktion müssen denselben TargetKey ableiten, wenn die
		// Feldauswahl nicht explizit übergeben wird (§1).
		fields = s.defaultProfileFields(paramString(params, "providerId"), paramString(params, "capabilityId"))
	}
	targetParams := ProfileTargetParams{
		SeriesID: paramString(params, "seriesId"),
		ProviderID: paramString(params, "providerId"),
		CapabilityID: paramString(params, "capabilityId"),
		Profile: paramString(params, "profile"),
		ProfileParams: paramString(params, "profileParams"),
		FieldIDs: fields,
	}
	target, bindReason := s.ResolveProfileTarget(targetParams)
	if bindReason != "" {
		return ProfileStockResult{Status: "unavailable", Reason: bindReason, Target: target}, nil
	}
	res, _ := s.computeProfileStock(target, r)
	return res, nil
}

// computeProfileStock gathers verified rows for the exact target and
// derives coverage, occupied spans and field occupancy from them.
// WHY a read error becomes status=unavailable with the concrete source:
// the infocard shows the cause and locks actions instead of reporting a
// false zero stock (plan §1/§2).
func (s *Service) computeProfileStock(target ProfileTarget, r domain.Range) (ProfileStockResult, string) {
	res := ProfileStockResult{
		Target: target, Status: "empty", ListingState: string(ListingMissing),
		Occupied: []domain.Range{}, Gaps: []domain.Range{},
		Signatures: []string{}, Fields: []ProfileFieldStock{},
		Publications: []ProfilePublication{}, FieldRules: ProfileFieldRules(target.Profile),
	}
	rows, duplicates, pubs, sigs, readReason := s.targetRows(target, r)
	if readReason != "" {
		res.Status, res.Reason = "unavailable", readReason
		return res, ""
	}
	res.Publications, res.Signatures = pubs, sigs
	res.Rows, res.Duplicates = len(rows), duplicates
	if len(rows) > 0 {
		res.Status = "ready"
	}
	// WHY listing evidence separated: read_error / not_registered /
	// missing_listing each carry a distinct cause, never a fake zero.
	listing, state := s.listingEvidence(target.SeriesID)
	res.ListingState = string(state)
	if target.Interval != string(domain.IntervalPT1M) {
		res.Denominator = false
		res.Reason = "Nur das PT1M-Raster hat eine bestätigte Sollmenge; andere Intervalle bleiben ohne Nenner."
	} else {
		rep, occupied := stockReport(r, listing, rows)
		res.Expected, res.Observed = rep.Expected, rep.Observed
		res.Denominator, res.Gaps, res.Coverage = rep.DenominatorOK, rep.Gaps, rep.Coverage
		res.Occupied = occupied
		if !rep.DenominatorOK {
			res.Reason = listingReason(state, rep.Reason)
		} else if len(rep.Gaps) > 0 && res.Reason == "" {
			res.Reason = fmt.Sprintf("%d bestätigte Lücken im Zeitraum", len(rep.Gaps))
		}
	}
	for _, f := range target.FieldSchema {
		rule, _ := ProfileFieldRuleFor(target.Profile, f)
		st := computeFieldStock(f, rule.Unit, rows)
		if state == ListingReadError && st.State == "empty" {
			st.State, st.Reason = "unavailable", "Listing-Nachweis nicht lesbar; Belegung nicht belegt"
		}
		res.Fields = append(res.Fields, st)
	}
	return res, ""
}

// targetRows reads and merges all durable, verified rows of the exact
// target in r. WHY one function for stock read and load composition:
// both must see the identical target evidence (plan §1/§4).
func (s *Service) targetRows(target ProfileTarget, r domain.Range) (
	[]ProfileRow, int, []ProfilePublication, []string, string,
) {
	pubs, err := s.ProfileStock.ListProfilePublications(target.Key())
	if err != nil {
		return nil, 0, nil, nil, "Publikationsindex nicht lesbar: " + err.Error()
	}
	var sets [][]ProfileRow
	var kept []ProfilePublication
	var sigs []string
	for i, p := range pubs {
		if p.Profile != target.Profile || p.SeriesID != target.SeriesID ||
			!p.Range.Overlaps(r) || p.TargetKey != target.Key() {
			continue
		}
		rows, rerr := s.ProfileStock.ReadProfileRows(p.Profile, p.ArtifactHash, int64(i+1))
		if rerr != nil {
			// WHY fail closed on a single unreadable artifact: a partial
			// union would understate the stored target.
			return nil, 0, nil, nil, fmt.Sprintf("Gespeichertes Ziel %s nicht lesbar (Artefakt %s): %s",
				p.PubID, p.ArtifactHash[:12], rerr.Error())
		}
		for _, row := range rows {
			if row.SeriesID != "" && row.SeriesID != target.SeriesID {
				return nil, 0, nil, nil, fmt.Sprintf("Artefakt %s gehört zu Serie %s, nicht %s",
					p.ArtifactHash[:12], row.SeriesID, target.SeriesID)
			}
			if row.SeriesID == "" {
				row.SeriesID = target.SeriesID
			}
		}
		sets = append(sets, rows)
		kept = append(kept, p)
		sigs = append(sigs, p.ArtifactHash)
	}
	// WHY parquet baseline: the verified bar catalog IS the durable
	// parquet result of this exact series/interval; other profiles never
	// read it (no fallback to default parquet).
	if target.Profile == ProfileParquet && s.Snapshot != nil {
		catRows, source, cerr := s.parquetCatalogRows(target.SeriesID, r)
		if cerr != nil {
			return nil, 0, nil, nil, "Parquet-Katalog nicht lesbar: " + cerr.Error()
		}
		sets = append(sets, catRows)
		if source != "" {
			sigs = append(sigs, source)
		}
	}
	all, duplicates := mergeProfileRows(sets...)
	return filterProfileRows(all, r), duplicates, kept, sigs, ""
}

// parquetCatalogRows reads verified bar objects of the selected series
// overlapping r. WHY overlapping snapshots only: a year of snapshots must
// not be decoded for a one-hour window (02 partition pruning).
func (s *Service) parquetCatalogRows(seriesID string, r domain.Range) ([]ProfileRow, string, error) {
	snaps, err := s.Snapshot.ListSnapshots(seriesID)
	if err != nil {
		return nil, "", err
	}
	var sets [][]ProfileRow
	var sig []string
	for _, snap := range snaps {
		start, e1 := time.Parse(time.RFC3339Nano, snap.Start)
		end, e2 := time.Parse(time.RFC3339Nano, snap.End)
		if e1 == nil && e2 == nil && (end.Before(r.Start) || !start.Before(r.End)) {
			continue
		}
		bars, berr := s.Snapshot.SnapshotBars(snap.SnapshotID, seriesID, r)
		if berr != nil {
			return nil, "", berr
		}
		rows := make([]ProfileRow, 0, len(bars))
		created, _ := time.Parse(time.RFC3339Nano, snap.CreatedAt)
		for _, b := range bars {
			rows = append(rows, barToProfileRow(b, snap.SnapshotID, created.UnixMilli()))
		}
		sets = append(sets, rows)
		sig = append(sig, snap.SnapshotID)
	}
	merged, _ := mergeProfileRows(sets...)
	return merged, strings.Join(sig, ","), nil
}

func (s *Service) listingEvidence(seriesID string) (time.Time, ListingState) {
	if ep, ok := any(s.Coverage).(ListingEvidencePort); ok {
		t, state, _ := ep.ListingEvidence(seriesID)
		return t, state
	}
	t, known := s.Snapshot.ListingStart(seriesID)
	if known {
		return t, ListingConfirmed
	}
	return time.Time{}, ListingMissing
}

func listingReason(state ListingState, fallback string) string {
	switch state {
	case ListingReadError:
		return "Listing-Nachweis nicht lesbar. Gespeicherte Werte sind bestätigt, die Sollmenge bleibt offen."
	case ListingNotRegistered:
		return "Serie nicht registriert. Gespeicherte Werte sind bestätigt, die Sollmenge bleibt offen."
	case ListingMissing:
		return "Kein bestätigter Handelsbeginn. Gespeicherte Werte sind bestätigt, die Sollmenge bleibt offen."
	}
	return fallback
}
