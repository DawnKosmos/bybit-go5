package bybit

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// CapabilityRow is one inventoried public offering (02 F3/F7).
// WHY three separate statuses: Inventarisiert != offline bedient != live
// geprueft. A row without evidence stays visible and blocks any blanket
// completeness claim.
type CapabilityRow struct {
	CapabilityID   string `json:"capabilityId"`
	Family         string `json:"family"`
	Market         string `json:"market,omitempty"`
	Transport      string `json:"transport"`
	DocumentPath   string `json:"documentPath"`
	DocumentStand  string `json:"documentStand"`
	Implementation string `json:"implementationStatus"` // dokumentiert-offen|offline-bedient
	LiveStatus     string `json:"liveStatus"`           // NOT_RUN until an approved probe
	EvidenceID     string `json:"evidenceId,omitempty"`
	Notes          string `json:"notes,omitempty"`
}

// BuildInventory walks the pinned Bybit documentation tree (docs/v5) and
// returns one row per documented .mdx source. It never claims support for
// combinations the sources do not document (no cartesian product).
// The single offline-bedient row is the spot PT1M kline path of A3.
func BuildInventory(docsRoot, documentStand string) ([]CapabilityRow, error) {
	var rows []CapabilityRow
	err := filepath.WalkDir(docsRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".mdx") {
			return nil
		}
		rel, rerr := filepath.Rel(docsRoot, path)
		if rerr != nil {
			return rerr
		}
		family := strings.Split(filepath.ToSlash(rel), "/")[0]
		base := strings.TrimSuffix(filepath.Base(path), ".mdx")
		rows = append(rows, CapabilityRow{
			CapabilityID:   "bybit." + family + "." + base,
			Family:         family,
			Transport:      "rest-or-ws (see source)",
			DocumentPath:   filepath.ToSlash(rel),
			DocumentStand:  documentStand,
			Implementation: "dokumentiert-offen",
			LiveStatus:     "NOT_RUN",
			Notes:          "endpoint/topic per source document; category combinations not asserted",
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	// The A3 implementation: spot bars PT1M via GET /v5/market/kline.
	// WHY live status from the registry: B1 probed it live (see
	// inventory_served.go); the row stays truthful without a second code path.
	rows = append(rows, CapabilityRow{
		CapabilityID:   SpotBarsCapabilityID,
		Family:         "market",
		Market:         "spot",
		Transport:      "rest",
		DocumentPath:   "market/kline.mdx",
		DocumentStand:  documentStand,
		Implementation: "offline-bedient",
		LiveStatus:     liveStatus(SpotBarsCapabilityID),
		EvidenceID:     "a3-local-httptest-fixture",
		Notes:          "GET /v5/market/kline category=spot interval=1; live probe B1 2026-12-25 (see liveEvidence)",
	})
	// B1 served families (Bars/Trades/Quotes/Buch/Derivate + streams).
	rows = append(rows, servedRows(documentStand)...)
	sort.Slice(rows, func(i, j int) bool { return rows[i].CapabilityID < rows[j].CapabilityID })
	return rows, nil
}

// InventoryCounts summarises rows by implementation status for the
// coverage counter (02: Abdeckung als Zaehler je Status).
func InventoryCounts(rows []CapabilityRow) map[string]int {
	counts := map[string]int{}
	for _, r := range rows {
		counts[r.Implementation]++
		counts["live:"+r.LiveStatus]++
	}
	return counts
}
