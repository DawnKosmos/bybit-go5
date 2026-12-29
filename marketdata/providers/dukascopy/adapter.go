package dukascopy

import (
	"fmt"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// Adapter ist bewusst ein passiver Inventar-Anbieter ohne S3-/HTTP-
// Client. WHY fail-closed (Plan §4.5/P6): Requester Pays erzeugt bei
// jedem Abruf Kosten; ohne verifizierten Pfad, Format und freigegebenes
// Kostenbudget darf keine Anfrage und keine LZMA-Abhängigkeit entstehen
// (§7.6 vertagt bis zum bestätigten Format).
type Adapter struct{}

func NewAdapter() *Adapter { return &Adapter{} }

func (a *Adapter) ID() string { return "dukascopy" }

func (a *Adapter) Capabilities() []app.CapabilityDescriptor { return Capabilities() }

func (a *Adapter) Instruments(capabilityID string) ([]app.InstrumentInfo, error) {
	return nil, fmt.Errorf("dukascopy %q blocked: %s", capabilityID, missingContractReason)
}

func (a *Adapter) FieldCatalog(string) []app.FieldInfo { return nil }

var _ app.ProviderAdapter = (*Adapter)(nil)
