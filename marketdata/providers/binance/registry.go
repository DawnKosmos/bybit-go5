package binance

// Registry-Anbindung (Provider-Plan P1): Deskriptoren aus dem bestehenden
// B2-Inventar (Inventory) abgeleitet — eine Fähigkeitswahrheit je Paket,
// keine zweite Liste. pipelineEnabled nur für Bars (der verdrahtete
// Fetch-Pfad); Trades/Book bleiben Adapter-Fähigkeiten ohne Pipeline.
import (
	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// ID implements app.ProviderAdapter.
func (a *Adapter) ID() string { return "binance" }

// Capabilities implements app.ProviderAdapter.
func (a *Adapter) Capabilities() []app.CapabilityDescriptor {
	rows := Inventory("")
	out := make([]app.CapabilityDescriptor, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.CapabilityDescriptor{
			CapabilityID:    r.CapabilityID,
			ProviderID:      "binance",
			Family:          descriptorFamily(r.CapabilityID),
			Market:          r.Market,
			Transport:       r.Transport,
			Access:          "public",
			Status:          r.Implementation,
			PipelineEnabled: r.CapabilityID == SpotBarsCapabilityID,
			LiveStatus:      r.LiveStatus,
			EvidenceID:      r.EvidenceID,
			DocumentPath:    r.DocumentPath,
			DocumentStand:   r.DocumentStand,
			Notes:           r.Notes,
			Raster:          "PT1M",
		})
	}
	return out
}

func descriptorFamily(capabilityID string) string {
	switch capabilityID {
	case SpotBarsCapabilityID:
		return "bars"
	case SpotTradesCapabilityID:
		return "trades"
	case SpotBookCapabilityID:
		return "book"
	default:
		return "market"
	}
}

// Instruments implements app.ProviderAdapter.
func (a *Adapter) Instruments(string) ([]app.InstrumentInfo, error) {
	return a.SpotInstruments()
}

// FieldCatalog implements app.ProviderAdapter per capability; the static
// bars catalog serves every capability of this adapter (MAINTENANCE.md).
func (a *Adapter) FieldCatalog(string) []app.FieldInfo {
	return a.StaticFieldCatalog()
}

var _ app.ProviderAdapter = (*Adapter)(nil)
