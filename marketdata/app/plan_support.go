package app

// WHY eigene Datei (coding-best-practice: modularisieren statt kürzen):
// Plan-Bindungsprüfung, Zeitintervall-Zusammenfassung und Plan-Hashes.
// Die gesamte Verantwortung wandert unverändert aus plan.go, ohne eine
// Zeile Logik zu entfernen oder zu verkürzen.
import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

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

// planHash bindet actor, budget, evidence versions and resolved intervals.
// Runtime fields (expiry, IDs of execution) are excluded so a replayed
// start binds the same content.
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
