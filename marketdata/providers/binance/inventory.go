package binance

// InventoryRow mirrors the Bybit capability-row shape (02 F3/F7) so
// both providers report coverage the same way (06 B2: getrennter
// Vertrag je Adapter, gleiche Zähler-Semantik). WHY own type: provider
// packages never import each other.
type InventoryRow struct {
	CapabilityID   string `json:"capabilityId"`
	Family         string `json:"family"`
	Market         string `json:"market,omitempty"`
	Transport      string `json:"transport"`
	DocumentPath   string `json:"documentPath"`
	DocumentStand  string `json:"documentStand"`
	Implementation string `json:"implementationStatus"` // dokumentiert-offen|offline-bedient
	LiveStatus     string `json:"liveStatus"`           // NOT_RUN|PASS (separate gate)
	EvidenceID     string `json:"evidenceId,omitempty"`
	Notes          string `json:"notes,omitempty"`
}

// LiveStatusPass marks a capability with an approved live probe.
const LiveStatusPass = "PASS"

// liveEvidence maps capabilityId -> evidence id of the approved B2
// live probe (api.binance.com only). WHY a registry instead of hardcoded
// PASS: a row without a probe stays NOT_RUN and visible (02: no blanket
// completeness claim); Binance.US never inherits B2's live evidence.
var liveEvidence = map[string]string{
	SpotBarsCapabilityID:   "b2-live-2026-12-25-bars_spot_pt1m#4449b7841cba",
	SpotTradesCapabilityID: "b2-live-2026-12-25-trades_spot_agg#c40d3e83bd54",
	SpotBookCapabilityID:   "b2-live-2026-12-25-book_spot_depth#44c01455c360",
}

func liveStatus(providerID, capabilityID string) string {
	if providerID == "binance" {
		if _, ok := liveEvidence[capabilityID]; ok {
			return LiveStatusPass
		}
	}
	return "NOT_RUN"
}

// Inventory lists this provider's public spot offerings served by an
// adapter: bars, aggregate trades, depth snapshot. Everything else
// (futures, options, margin, streams) stays dokumentiert-offen in the
// B2 report instead of being claimed by cartesian product.
// WHY parameterized: one implementation serves binance.com and
// binance.us; each instance keeps its own capability IDs and evidence.
func (a *Adapter) Inventory(documentStand string) []InventoryRow {
	specs := []struct{ id, family, transport, doc, evidence, notes string }{
		{a.barsCapabilityID(), "market", "rest", "docs/api/rest-api.md (klines)", "b2-offline-klines#adapter_test", "GET /api/v3/klines interval=1m; turnover = quote volume"},
		{a.tradesCapabilityID(), "market", "rest", "docs/api/rest-api.md (aggTrades)", "b2-offline-aggtrades#adapter_test", "GET /api/v3/aggTrades; taker side from buyerMaker flag"},
		{a.bookCapabilityID(), "market", "rest", "docs/api/rest-api.md (depth)", "b2-offline-depth#adapter_test", "GET /api/v3/depth snapshot; time from Date header"},
	}
	if a.providerID() == BinanceUSProviderID {
		// WHY kein live-PASS und keine Endpunkt-Paritätsbehauptung:
		// Binance.US ist eine eigene Entität; die Primärdoku zu
		// Endpunktumfang und Nutzungsbedingungen ist in dieser
		// Sitzung nicht verifiziert (Web-Recherche blockiert).
		documentStand = "2026-12-30 parametrisierter Adapter; Binance.US-Endpunktparität nicht primär verifiziert, keine Live-Probe"
	}
	rows := make([]InventoryRow, 0, len(specs))
	for _, s := range specs {
		rows = append(rows, InventoryRow{
			CapabilityID: s.id, Family: s.family, Market: "spot",
			Transport: s.transport, DocumentPath: s.doc, DocumentStand: documentStand,
			Implementation: "offline-bedient", LiveStatus: liveStatus(a.providerID(), s.id),
			EvidenceID: s.evidence, Notes: s.notes,
		})
	}
	return rows
}

// Inventory keeps the original package-level call for existing tests.
func Inventory(documentStand string) []InventoryRow {
	return (&Adapter{}).Inventory(documentStand)
}

// InventoryCounts summarises rows by implementation and live status.
func InventoryCounts(rows []InventoryRow) map[string]int {
	counts := map[string]int{}
	for _, r := range rows {
		counts[r.Implementation]++
		counts["live:"+r.LiveStatus]++
	}
	return counts
}
