package app

import "strings"

// isBoundSpotCapability ist der Legacy-Fallback ohne Registry
// (Altdaten); im Registry-Modus entscheidet p.boundSpotCapability
// über die deklarierte Capability (Plan §4.5).
func isBoundSpotCapability(capabilityID string) bool {
	return strings.HasPrefix(capabilityID, "bybit.spot.bars.") ||
		strings.HasPrefix(capabilityID, "binance.spot.bars.")
}

// Provider-Bindungsableitung für Pläne und abgeleitete Jobs
// (Provider-Adapter-Plan P1/§4.5), aus plan.go ausgelagert
// (Modularisieren statt kürzen, coding-best-practice §1):
// dieselben Regeln für Plan-Bindung, Jobs und Snapshot-Herkunft.

// derivedJobProvider leitet die skalare Job-Provider-ID aus den
// Quellserien ab (Plan §4.5, abgeleitete Jobs): haben alle Quellen
// denselben gebundenen Provider, trägt der Job diese ID; bei gemischter
// oder ungeklärter Herkunft bleibt sie leer (Einzelherkunft steht in
// der Lineage). Völlig ungebundene Altbestände fallen dokumentiert auf
// bybit zurück — dieselbe Legacy-Regel wie im Planner.
func (s *Service) derivedJobProvider(seriesIDs []string) string {
	bp, ok := s.Coverage.(InstrumentBindingPort)
	if !ok || len(seriesIDs) == 0 {
		return "bybit"
	}
	seen := map[string]bool{}
	unbound := false
	for _, sid := range seriesIDs {
		if prov, _, bound := bp.InstrumentBinding(sid); bound {
			seen[prov] = true
		} else {
			unbound = true
		}
	}
	if len(seen) == 1 && !unbound {
		for p := range seen {
			return p
		}
	}
	if len(seen) == 0 {
		return "bybit"
	}
	return ""
}

// providerFromSnapshots leitet die Job-Provider-ID aus den Serien der
// referenzierten Snapshots ab (export/recipe ohne direkte SeriesIDs).
// WHY SnapshotSeries statt Raten: die Bindung kommt aus demselben
// Katalog wie die Daten selbst; ohne Snapshot-Port gilt Legacy-bybit.
func (s *Service) providerFromSnapshots(snapshotIDs []string) string {
	if s.Snapshot == nil {
		return "bybit"
	}
	var series []string
	for _, snap := range snapshotIDs {
		if ss, err := s.Snapshot.SnapshotSeries(snap); err == nil {
			series = append(series, ss...)
		}
	}
	return s.derivedJobProvider(series)
}
