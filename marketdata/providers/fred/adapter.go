package fred

import (
	"fmt"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// Adapter erfüllt die Registry-Schnittstelle (app.ProviderAdapter).
// WHY keine Instrumente aus dem Nichts: FRED liefert Makro-Serien erst
// über authentifizierte Discovery (/series/search); ohne Key und ohne
// verdrahtete Makro-Pipeline gibt es hier keine ladbaren Instrumente
// (§4.5, §7.4). Fields sind die dokumentierten Antwortfelder.
type Adapter struct {
	Client *Adapter
}

func NewAdapter() *Adapter {
	return &Adapter{}
}

func (a *Adapter) ID() string { return "fred" }

func (a *Adapter) Capabilities() []app.CapabilityDescriptor { return Capabilities() }

func (a *Adapter) Instruments(capabilityID string) ([]app.InstrumentInfo, error) {
	return nil, fmt.Errorf("fred: keine statischen Instrumente für %q; Serien-Discovery erfordert %s und die Makro-Pipeline ist nicht verdrahtet", capabilityID, KeyEnvName)
}

func (a *Adapter) FieldCatalog(capabilityID string) []app.FieldInfo {
	switch capabilityID {
	case ObservationsCapabilityID:
		return []app.FieldInfo{
			{FieldID: "date", Path: "observations[].date", Types: []string{"string"}, Unit: "date", Status: "documented"},
			{FieldID: "value", Path: "observations[].value", Types: []string{"decimal_string"}, Unit: "series_units", Status: "documented"},
			{FieldID: "realtime_start", Path: "observations[].realtime_start", Types: []string{"string"}, Unit: "date", Status: "documented"},
			{FieldID: "realtime_end", Path: "observations[].realtime_end", Types: []string{"string"}, Unit: "date", Status: "documented"},
		}
	case SearchCapabilityID, MetadataCapabilityID:
		return []app.FieldInfo{
			{FieldID: "id", Path: "seriess[].id", Types: []string{"string"}, Unit: "series_id", Status: "documented"},
			{FieldID: "title", Path: "seriess[].title", Types: []string{"string"}, Unit: "text", Status: "documented"},
			{FieldID: "units", Path: "seriess[].units", Types: []string{"string"}, Unit: "text", Status: "documented"},
			{FieldID: "frequency", Path: "seriess[].frequency", Types: []string{"string"}, Unit: "text", Status: "documented"},
		}
	default:
		return nil
	}
}
