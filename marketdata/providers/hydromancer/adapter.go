package hydromancer

import (
	"fmt"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// Adapter ist bewusst ein passiver Inventar-Anbieter ohne HTTP-/Parquet-
// Client. WHY fail-closed (Plan §4.5/P5): ohne verifizierten Datenvertrag
// darf kein Netzaufruf, kein Download und kein erfundenes Schema entstehen;
// der blocked-Eintrag bleibt im Dashboard mit konkretem Grund sichtbar.
type Adapter struct{}

func NewAdapter() *Adapter { return &Adapter{} }

func (a *Adapter) ID() string { return "hydromancer" }

func (a *Adapter) Capabilities() []app.CapabilityDescriptor { return Capabilities() }

func (a *Adapter) Instruments(capabilityID string) ([]app.InstrumentInfo, error) {
	return nil, fmt.Errorf("hydromancer %q blocked: %s", capabilityID, missingContractReason)
}

func (a *Adapter) FieldCatalog(string) []app.FieldInfo { return nil }

var _ app.ProviderAdapter = (*Adapter)(nil)
