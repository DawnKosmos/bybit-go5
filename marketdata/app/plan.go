package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// WHY 15 Minuten: Planablauf ist im Vertrag fixiert (03). Ein abgelaufener
// Plan wird beim Start mit EXPIRED abgelehnt, nie still verlaengert.
const PlanTTL = 15 * time.Minute

// EstimatedBytesPerRow is the planner's size forecast constant.
// WHY: forecasts carry uncertainty (03); the hard budget is enforced at
// booking time against the estimate, and unknown sizes count conservatively.
const EstimatedBytesPerRow = 160

const PageMinutes = 200 // provider page size used by forecasts (A3 adapter)

type Budget struct {
	MaxRequests   int64 `json:"maxRequests"`
	MaxBytes      int64 `json:"maxBytes"`
	MaxDurationMs int64 `json:"maxDurationMs"`
}

type SeriesPlan struct {
	SeriesID string `json:"seriesId"`
	Symbol   string `json:"symbol,omitempty"`
	// WHY Bindung im Plan (Plan §4.5): Provider/Capability stammen aus
	// der registrierten Instrumentenbindung und gehören in Plan und
	// Hash — fetch_start routet daraus, nie aus ID-Präfixen oder Literalen.
	ProviderID   string         `json:"providerId,omitempty"`
	CapabilityID string         `json:"capabilityId,omitempty"`
	Reusable     []domain.Range `json:"reusable,omitempty"`
	Missing      []domain.Range `json:"missing,omitempty"`
	Unclear      []domain.Range `json:"unclear,omitempty"`
	Fetch        []domain.Range `json:"fetch,omitempty"`
	Observed     int            `json:"observed"`
	Expected     int            `json:"expected"`
	Duplicates   int            `json:"duplicates"`
}

type Plan struct {
	ID               string       `json:"planId"`
	ActorID          string       `json:"actorId"`
	Mode             string       `json:"mode"`
	DiscoveryVersion string       `json:"discoveryVersion"`
	SnapshotID       string       `json:"snapshotId,omitempty"`
	Range            domain.Range `json:"range"`
	Budget           Budget       `json:"budget"`
	Series           []SeriesPlan `json:"series"`
	Reason           string       `json:"reason,omitempty"`
	EstRequests      int64        `json:"estimatedRequests"`
	EstRows          int64        `json:"estimatedRows"`
	EstBytes         int64        `json:"estimatedBytes"`
	Feasible         bool         `json:"feasible"`
	Warnings         []string     `json:"warnings,omitempty"`
	Hash             string       `json:"planHash"`
	CreatedAt        time.Time    `json:"createdAt"`
	ExpiresAt        time.Time    `json:"expiresAt"`
}

type PlanInput struct {
	SeriesIDs []string
	// ProviderID/CapabilityID: explizite Bindung aus der Anfrage
	// (fetch_plan-Params). WHY: registrierte Bindung gewinnt; explizit
	// gilt nur für Serien ohne registrierte Bindung (s. MakePlan).
	ProviderID       string
	CapabilityID     string
	Range            domain.Range
	DiscoveryVersion string
	SnapshotID       string
	Mode             string // history|backfill|live|revalidate
	Budget           Budget
	Reason           string
}

// CoveragePort supplies the evidence the planner binds (03:=no online
// probe during planning; existing evidence only).
type CoveragePort interface {
	FinalBarTimes(seriesID string, r domain.Range) ([]time.Time, error)
	ListingStart(seriesID string) (time.Time, bool)
	InstrumentSymbol(seriesID string) (string, bool)
}

// InstrumentBindingPort (optional): persistierte Provider-Bindung je
// Serie (storage.InstrumentBinding). WHY optional statt Pflicht im
// CoveragePort: Test-Doubles ohne Bindungs-Spalte bleiben gültig; der
// Planner fällt dann auf explizite Plan-Parameter/Legacy zurück.
type InstrumentBindingPort interface {
	InstrumentBinding(seriesID string) (providerID, capabilityID string, ok bool)
}

// ListingState (Fixplan §3): getrennte Listing-Evidenz. WHY ein Typ in
// app: storage importiert app (nicht umgekehrt) — die Store-Implementierung
// aliasiert diesen Typ, damit Port und Implementierung exakt matchen.
type ListingState string

const (
	ListingConfirmed     ListingState = "confirmed"
	ListingMissing       ListingState = "missing_listing"
	ListingNotRegistered ListingState = "not_registered"
	ListingReadError     ListingState = "read_error"
)

// ListingEvidencePort (optional, Fixplan §3): getrennte
// Listing-Evidenz confirmed|missing_listing|not_registered|read_error.
// WHY optional statt CoveragePort-Pflicht: bestehende Test-Doubles und
// Aufrufer behalten die bool-Semantik; nur die echte Store-Implementierung
// liefert die getrennten Gründe für coverage_get.
type ListingEvidencePort interface {
	ListingEvidence(seriesID string) (time.Time, ListingState, error)
}

type Planner struct {
	Coverage  CoveragePort
	Clock     Clock
	Providers *ProviderRegistry
}

// boundSpotCapability nutzt im Registry-Modus die deklarierte
// Capability-Bindung (Family=bars, PipelineEnabled) statt eines
// ID-Präfixes (Plan §4.5, WHY: IDs sind opak). Ohne Registry gilt
// die historische Bybit/Binance-Fallback-Regel für Altdaten.
func (p *Planner) boundSpotCapability(providerID, capabilityID string) bool {
	if p.Providers != nil {
		return p.Providers.IsBoundSpotCapability(providerID, capabilityID)
	}
	return isBoundSpotCapability(capabilityID)
}

func minuteRanges(times []time.Time) []domain.Range {
	if len(times) == 0 {
		return nil
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	var out []domain.Range
	start, prev := times[0], times[0]
	for _, t := range times[1:] {
		if t.Equal(prev.Add(time.Minute)) {
			prev = t
			continue
		}
		out = append(out, domain.Range{Start: start, End: prev.Add(time.Minute)})
		start, prev = t, t
	}
	return append(out, domain.Range{Start: start, End: prev.Add(time.Minute)})
}

// MakePlan binds actor, evidence versions, resolved intervals per series
// and hard budgets into a hashed plan (03 "Planung").
func (p *Planner) MakePlan(actor Actor, in PlanInput) (Plan, *domain.AppError) {
	if err := in.Range.Validate(); err != nil {
		return Plan{}, err.(*domain.AppError)
	}
	if in.Mode == "revalidate" && in.Reason == "" {
		return Plan{}, domain.InvalidInput("reason", "revalidate requires an explicit reason")
	}
	if in.Mode == "live" && in.Budget.MaxDurationMs <= 0 {
		return Plan{}, domain.InvalidInput("budget", "live mode requires a positive runtime budget (maxDurationMs)")
	}
	if in.Budget.MaxRequests <= 0 || in.Budget.MaxBytes <= 0 {
		return Plan{}, domain.InvalidInput("budget", "budget maxRequests and maxBytes must be positive")
	}
	if len(in.SeriesIDs) == 0 || len(in.SeriesIDs) > 20 {
		return Plan{}, domain.InvalidInput("seriesIds", "1-20 series required")
	}
	now := p.Clock.Now()
	plan := Plan{
		ID:               domain.NewID("plan"),
		ActorID:          actor.ID,
		Mode:             in.Mode,
		DiscoveryVersion: in.DiscoveryVersion,
		SnapshotID:       in.SnapshotID,
		Range:            in.Range,
		Budget:           in.Budget,
		Reason:           in.Reason,
		CreatedAt:        now,
		ExpiresAt:        now.Add(PlanTTL),
		Feasible:         true,
	}
	for _, sid := range in.SeriesIDs {
		sp := SeriesPlan{SeriesID: sid}
		if sym, ok := p.Coverage.InstrumentSymbol(sid); ok {
			sp.Symbol = sym
		}
		// WHY Bindungs-Reihenfolge (Plan §4.5): registrierte Bindung gewinnt,
		// dann explizite Plan-Parameter, dann Legacy-Bybit NUR für
		// Altbestand ohne Bindung. Eine binance-Serie ohne Bindung ist ein
		// Fehler — nie still mit Bybit laden.
		if bp, ok := p.Coverage.(InstrumentBindingPort); ok {
			if prov, capID, bound := bp.InstrumentBinding(sid); bound {
				sp.ProviderID, sp.CapabilityID = prov, capID
			}
		}
		if sp.ProviderID == "" && in.ProviderID != "" {
			sp.ProviderID, sp.CapabilityID = in.ProviderID, in.CapabilityID
		}
		if sp.ProviderID == "" {
			if strings.HasPrefix(sid, "instr_binance_") {
				return Plan{}, domain.InvalidInput("seriesIds", "series "+sid+" has no provider binding (register via instruments_list first)")
			}
			sp.ProviderID = "bybit"
		}
		if sp.CapabilityID == "" {
			// WHY Registry statt Provider-Switch (Plan §4.5): jede
			// registrierte Bars-Capability mit Pipeline erhält ihre
			// Default-Bindung; der Switch bleibt nur für den
			// Legacy-Betrieb ohne Registry (§4.5 Altdaten-Fallback).
			if p.Providers != nil {
				if capID, ok := p.Providers.DefaultBarsCapability(sp.ProviderID); ok {
					sp.CapabilityID = capID
				}
			} else {
				switch sp.ProviderID {
				case "bybit":
					sp.CapabilityID = "bybit.spot.bars.pt1m"
				case "binance":
					sp.CapabilityID = "binance.spot.bars.pt1m"
				}
			}
		}
		listing, known := p.Coverage.ListingStart(sid)
		times, err := p.Coverage.FinalBarTimes(sid, in.Range)
		if err != nil {
			return Plan{}, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
		}
		rep := domain.CheckSlots(in.Range, listing, time.Time{}, times)
		sp.Expected, sp.Observed, sp.Duplicates = rep.Expected, rep.Observed, rep.Duplicates
		sp.Reusable = minuteRanges(times)
		switch {
		case !known && in.Mode == "backfill" && sp.Symbol != "" && sp.CapabilityID != "" &&
			p.boundSpotCapability(sp.ProviderID, sp.CapabilityID) && strings.TrimSpace(in.Reason) != "":
			// WHY Capability-/Provider-Bindung statt ID-Präfix (Plan §4.5):
			// ein bestätigter Backfill darf nur für eine gebundene Spot-
			// Bars-Capability laufen — für Bybit, Binance und Binance.US
			// über dieselbe Registry-Regel, ohne ID-Semantik zu raten.
			sp.Unclear = []domain.Range{in.Range}
			sp.Fetch = domain.CheckSlots(in.Range, in.Range.Start, time.Time{}, times).Gaps
			plan.Warnings = append(plan.Warnings, "Listing-Datum unbekannt. "+sp.ProviderID+" wird nur für noch nicht gespeicherte Minuten im gewählten Zeitraum abgefragt.")
		case !known:
			sp.Unclear = []domain.Range{in.Range}
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("series %s: listing epoch unknown, interval unclear (probe offered, not auto-fetched)", sid))
		case in.Mode == "revalidate":
			sp.Fetch = []domain.Range{in.Range}
		default:
			sp.Missing = rep.Gaps
			sp.Fetch = rep.Gaps
		}
		var minutes int64
		for _, fr := range sp.Fetch {
			m := int64(fr.End.Sub(fr.Start) / time.Minute)
			minutes += m
			plan.EstRequests += (m + PageMinutes - 1) / PageMinutes
		}
		plan.EstRows += minutes
		plan.Series = append(plan.Series, sp)
	}
	// WHY gemischt hart abweisen (Plan §4.5): ein Fetch-Plan darf nur
	// Serien derselben Capability umfassen. Gemischte Provider oder
	// Capabilities werden vor Persistenz als INVALID_INPUT abgewiesen.
	{
		seen := map[string]bool{}
		for _, sp := range plan.Series {
			seen[sp.ProviderID+"|"+sp.CapabilityID] = true
		}
		if len(seen) > 1 {
			return Plan{}, domain.InvalidInput("seriesIds", "mixed providers/capabilities in one fetch plan (each series must share provider and capability)")
		}
	}
	plan.EstBytes = plan.EstRows * EstimatedBytesPerRow
	if plan.EstRequests > in.Budget.MaxRequests || plan.EstBytes > in.Budget.MaxBytes {
		plan.Feasible = false
		plan.Warnings = append(plan.Warnings, "forecast exceeds hard budget (LIMIT at start; split the range)")
	}
	plan.Hash = planHash(plan)
	return plan, nil
}

// planHash covers the bound content (03): actor, mode, range, budgets,
// evidence versions and resolved intervals. Runtime fields (expiry, IDs
// of execution) are excluded so a replayed start binds the same content.
func planHash(p Plan) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s|%s|%s|%s|%d|%d|%d|%s|%s\n", p.ActorID, p.Mode, p.DiscoveryVersion, p.SnapshotID,
		domain.FormatUTC(p.Range.Start), p.Budget.MaxRequests, p.Budget.MaxBytes, p.Budget.MaxDurationMs,
		domain.FormatUTC(p.Range.End), p.Reason)
	for _, sp := range p.Series {
		// WHY Bindung im Hash (Plan §4.5): Provider/Capability gehören zur
		// gebundenen Planidentität — ein Start mit anderer Bindung ist ein
		// anderer Plan und muss am Hash scheitern.
		fmt.Fprintf(h, "%s:%s|%s:%v|%v|%v\n", sp.SeriesID, sp.ProviderID, sp.CapabilityID, sp.Fetch, sp.Missing, sp.Unclear)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// PayloadHash canonicalises start params for idempotency comparison.
func PayloadHash(operation string, parts ...string) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|", operation)
	for _, p := range parts {
		fmt.Fprintf(h, "%s|", p)
	}
	return hex.EncodeToString(h.Sum(nil))
}
