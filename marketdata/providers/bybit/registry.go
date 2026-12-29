package bybit

// Registry-Anbindung (Provider-Plan P1): der Bybit-Adapter meldet seine
// Capability-Deskriptoren aus dem bestehenden B1-Inventar (servedRows)
// statt einer zweiten, parallelen Fähigkeitsliste. WHY Ableitung aus
// servedRows: Implementation/Live-Status/Evidence bleiben eine Wahrheit;
// pipelineEnabled ist nur für den verdrahteten Spot-Bars-Pfad wahr.
import (
	"strings"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// ID implements app.ProviderAdapter.
func (a *Adapter) ID() string { return "bybit" }

// Capabilities implements app.ProviderAdapter.
func (a *Adapter) Capabilities() []app.CapabilityDescriptor {
	// WHY spot row + servedRows: exakt die Zeilen, die BuildInventory
	// ohne Dokumentationsbaum liefert (A3-Spot-Bars + B1-Familien) —
	// keine zweite Fähigkeitswahrheit neben inventory.go.
	rows := append([]CapabilityRow{{
		CapabilityID:   SpotBarsCapabilityID,
		Family:         "market",
		Market:         "spot",
		Transport:      "rest",
		DocumentPath:   "market/kline.mdx",
		Implementation: "offline-bedient",
		LiveStatus:     liveStatus(SpotBarsCapabilityID),
		EvidenceID:     "a3-local-httptest-fixture",
		Notes:          "GET /v5/market/kline category=spot interval=1; live probe B1 2026-12-25 (see liveEvidence)",
	}}, servedRows("")...)
	out := make([]app.CapabilityDescriptor, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.CapabilityDescriptor{
			CapabilityID:    r.CapabilityID,
			ProviderID:      "bybit",
			Family:          descriptorFamily(r.CapabilityID),
			Market:          r.Market,
			Transport:       r.Transport,
			Access:          "public",
			Status:          descriptorStatus(r.Implementation),
			PipelineEnabled: r.CapabilityID == SpotBarsCapabilityID && a.category() == "spot",
			LiveStatus:      r.LiveStatus,
			EvidenceID:      r.EvidenceID,
			DocumentPath:    r.DocumentPath,
			DocumentStand:   r.DocumentStand,
			Notes:           r.Notes,
			Raster:          descriptorRaster(r.CapabilityID),
			Unit:            descriptorUnit(r.CapabilityID),
		})
	}
	return out
}

// Instruments implements app.ProviderAdapter (capability/unabhängig:
// Spot-Instrumente der eingestellten Kategorie).
func (a *Adapter) Instruments(string) ([]app.InstrumentInfo, error) {
	return a.SpotInstruments()
}

// FieldCatalog implements app.ProviderAdapter per capability; the spot
// bars catalog (StaticFieldCatalog) serves every capability of this
// adapter — the A3 static shape is the documented catalog (MAINTENANCE).
func (a *Adapter) FieldCatalog(string) []app.FieldInfo {
	return a.StaticFieldCatalog()
}

func descriptorFamily(capabilityID string) string {
	switch {
	case strings.Contains(capabilityID, ".bars."):
		return "bars"
	case strings.Contains(capabilityID, ".trades."):
		return "trades"
	case strings.Contains(capabilityID, ".book."):
		return "book"
	case strings.Contains(capabilityID, ".quotes."):
		return "quotes"
	case strings.Contains(capabilityID, "funding"):
		return "funding"
	case strings.Contains(capabilityID, "open-interest"):
		return "open-interest"
	default:
		return "market"
	}
}

func descriptorStatus(implementation string) string {
	if implementation == "offline-bedient" {
		return "offline-bedient"
	}
	return implementation
}

func descriptorRaster(capabilityID string) string {
	if strings.HasSuffix(capabilityID, ".pt1m") {
		return "PT1M"
	}
	return ""
}

func descriptorUnit(capabilityID string) string {
	if strings.Contains(capabilityID, "open-interest") {
		return "base coin"
	}
	return ""
}

var _ app.ProviderAdapter = (*Adapter)(nil)
