package app

// Provider-Plattform (Provider-Adapter-Plan P1, §4.5): Adapter melden
// Capability-Deskriptoren an; Service/UI kennen keine konkreten
// Provider. WHY Registry statt svc.Provider-Einzelfeld: capabilities_list
// liefert Inventarzeilen je (Provider, Capability) mit getrenntem
// Umsetzungs-, Zugangs- und Live-Status; Routing löst Adapter und
// Fetcher über die Registry — kein hartkodiertes "bybit" mehr.
import (
	"fmt"
	"os"
	"sort"
)

// CapabilityDescriptor beschreibt eine Provider-Fähigkeit (09-Vertrag).
// WHY Felder getrennt: status = Umsetzung, accessStatus = Laufzeitzugang,
// liveStatus = belegte Live-Probe, pipelineEnabled = verdrahteter
// Fetch-Pfad. Adapter-only-Zeilen bleiben sichtbar, sind aber nie
// ausführbar (Fetch verlangt pipelineEnabled + Zugang).
type CapabilityDescriptor struct {
	CapabilityID    string   `json:"capabilityId"`
	ProviderID      string   `json:"providerId"`
	Family          string   `json:"family"`
	Market          string   `json:"market"`
	Transport       string   `json:"transport"`
	Raster          string   `json:"raster,omitempty"`
	Unit            string   `json:"unit,omitempty"`
	Access          string   `json:"access"` // public|api_key|requester_pays|…
	AuthEnvNames    []string `json:"authEnvNames,omitempty"`
	Status          string   `json:"status"` // implemented|offline-bedient|dokumentiert-offen|blocked
	PipelineEnabled bool     `json:"pipelineEnabled"`
	LiveStatus      string   `json:"liveStatus"` // NOT_RUN|PASS
	EvidenceID      string   `json:"evidenceId,omitempty"`
	DocumentPath    string   `json:"documentPath,omitempty"`
	DocumentStand   string   `json:"documentStand,omitempty"`
	Notes           string   `json:"notes,omitempty"`
	DisabledReason  string   `json:"disabledReason,omitempty"`
}

// InventoryRow ist die capabilities_list-Zeile: Deskriptor plus
// berechneter Zugangsstatus. WHY berechnet statt deskriptor-seitig:
// der Zugang hängt von der Laufzeitumgebung ab (Env-Key vorhanden?),
// nicht vom Code.
type InventoryRow struct {
	CapabilityDescriptor
	AccessStatus string `json:"accessStatus"` // ready|access_required|blocked
}

// ProviderAdapter ist die Consumer-Schicht der Registry: jeder konkrete
// Provider (providers/…) implementiert sie; app importiert keinen
// konkreten Provider (01-Grenze).
type ProviderAdapter interface {
	ID() string
	Capabilities() []CapabilityDescriptor
	Instruments(capabilityID string) ([]InstrumentInfo, error)
	FieldCatalog(capabilityID string) []FieldInfo
}

// ProviderRegistry hält Adapter je Provider und Capability.
// WHY EnvPresent injizierbar: Tests und Secret-Abwesenheit dürfen nie
// echte Keys lesen müssen; Default liest nur die Anwesenheit (os.Getenv
// != ""), niemals Werte in Ausgaben.
type ProviderRegistry struct {
	EnvPresent   func(name string) bool
	adapters     map[string]ProviderAdapter
	byCapability map[string]ProviderAdapter
	descriptors  map[string]CapabilityDescriptor
}

func NewProviderRegistry() *ProviderRegistry {
	return &ProviderRegistry{
		adapters:     map[string]ProviderAdapter{},
		byCapability: map[string]ProviderAdapter{},
		descriptors:  map[string]CapabilityDescriptor{},
	}
}

// Register meldet Adapter + Deskriptoren an. Doppelte Provider- oder
// Capability-IDs sind ein Konfigurationsfehler und schlagen hart fehl
// (kein stilles Überschreiben einer registrierten Route).
func (r *ProviderRegistry) Register(a ProviderAdapter) error {
	if a == nil || a.ID() == "" {
		return fmt.Errorf("provider registry: adapter without id")
	}
	if _, dup := r.adapters[a.ID()]; dup {
		return fmt.Errorf("provider registry: duplicate provider id %q", a.ID())
	}
	caps := a.Capabilities()
	for _, c := range caps {
		if c.CapabilityID == "" {
			return fmt.Errorf("provider registry: %s capability without id", a.ID())
		}
		if _, dup := r.byCapability[c.CapabilityID]; dup {
			return fmt.Errorf("provider registry: duplicate capability id %q", c.CapabilityID)
		}
	}
	r.adapters[a.ID()] = a
	for _, c := range caps {
		c.ProviderID = a.ID()
		r.byCapability[c.CapabilityID] = a
		r.descriptors[c.CapabilityID] = c
	}
	return nil
}

// Adapter returns the adapter for a provider ID.
func (r *ProviderRegistry) Adapter(providerID string) (ProviderAdapter, bool) {
	a, ok := r.adapters[providerID]
	return a, ok
}

// Resolve löst (providerID, capabilityID) → Adapter + Deskriptor.
// capabilityID gewinnt (präziser); unbekannte IDs sind Fehler mit Grund,
// nie stiller Fallback auf einen anderen Provider (fail-closed, §4.5).
func (r *ProviderRegistry) Resolve(providerID, capabilityID string) (ProviderAdapter, CapabilityDescriptor, error) {
	if capabilityID != "" {
		a, ok := r.byCapability[capabilityID]
		if !ok {
			return nil, CapabilityDescriptor{}, fmt.Errorf("unknown capability %q", capabilityID)
		}
		d := r.descriptors[capabilityID]
		if providerID != "" && providerID != d.ProviderID {
			return nil, CapabilityDescriptor{}, fmt.Errorf("capability %q belongs to provider %q, not %q", capabilityID, d.ProviderID, providerID)
		}
		return a, d, nil
	}
	if providerID != "" {
		a, ok := r.adapters[providerID]
		if !ok {
			return nil, CapabilityDescriptor{}, fmt.Errorf("unknown provider %q", providerID)
		}
		// Erster Deskriptor des Providers in ID-Reihenfolge (stabil).
		var best CapabilityDescriptor
		found := false
		for _, d := range r.descriptors {
			if d.ProviderID == providerID && (!found || d.CapabilityID < best.CapabilityID) {
				best, found = d, true
			}
		}
		if !found {
			return nil, CapabilityDescriptor{}, fmt.Errorf("provider %q has no capabilities", providerID)
		}
		return a, best, nil
	}
	return nil, CapabilityDescriptor{}, fmt.Errorf("providerId or capabilityId required")
}

// Descriptor returns the registering descriptor for a capability.
func (r *ProviderRegistry) Descriptor(capabilityID string) (CapabilityDescriptor, bool) {
	d, ok := r.descriptors[capabilityID]
	return d, ok
}

// IsBoundSpotCapability prüft die Registry-Bindung statt eines
// Provider-/Capability-ID-Präfixes (Plan §4.5: IDs sind opak). Damit
// greift der begrenzte Backfill automatisch für jede registrierte
// Bars-Capability mit Pipeline (bybit, binance, binance.us …), ohne
// weitere hartkodierte Provider-Liste.
func (r *ProviderRegistry) IsBoundSpotCapability(providerID, capabilityID string) bool {
	d, ok := r.descriptors[capabilityID]
	return ok && d.ProviderID == providerID && d.Family == "bars" && d.PipelineEnabled
}

// DefaultBarsCapability liefert die erste ausführbare Bars-Capability
// eines Providers (stabile ID-Reihenfolge) für Bestandsfälle ohne
// explizite Capability-Bindung.
func (r *ProviderRegistry) DefaultBarsCapability(providerID string) (string, bool) {
	var best string
	found := false
	for _, d := range r.descriptors {
		if d.ProviderID == providerID && d.Family == "bars" && d.PipelineEnabled && (!found || d.CapabilityID < best) {
			best, found = d.CapabilityID, true
		}
	}
	return best, found
}

func (r *ProviderRegistry) envPresent(name string) bool {
	if r.EnvPresent != nil {
		return r.EnvPresent(name)
	}
	return os.Getenv(name) != ""
}

// AccessStatusOf berechnet den Laufzeit-Zugang eines Deskriptors.
// Fehlender Key ⇒ access_required mit benanntem Grund und KEIN
// Netzwerkversuch (das Gate greift vor jeder Provider-Anfrage).
func (r *ProviderRegistry) AccessStatusOf(d CapabilityDescriptor) (string, string) {
	if d.Status == "blocked" {
		reason := d.DisabledReason
		if reason == "" {
			reason = "capability blocked (see provider maintenance notes)"
		}
		return "blocked", reason
	}
	for _, env := range d.AuthEnvNames {
		if !r.envPresent(env) {
			return "access_required", fmt.Sprintf("env %s fehlt", env)
		}
	}
	if d.Access != "public" && len(d.AuthEnvNames) == 0 && d.Access != "" {
		return "access_required", "access credentials not configured"
	}
	return "ready", d.DisabledReason
}

// Inventory liefert alle Deskriptoren als Inventarzeilen, stabil nach
// (providerId, capabilityId) sortiert, optional gefiltert (Filter vor
// Paging ist Aufgabe des Aufrufers; hier Filtern vor Sortieren).
func (r *ProviderRegistry) Inventory(providerID, capabilityID, family string) []InventoryRow {
	rows := make([]InventoryRow, 0, len(r.descriptors))
	for _, d := range r.descriptors {
		if providerID != "" && d.ProviderID != providerID {
			continue
		}
		if capabilityID != "" && d.CapabilityID != capabilityID {
			continue
		}
		if family != "" && d.Family != family {
			continue
		}
		status, reason := r.AccessStatusOf(d)
		rows = append(rows, InventoryRow{CapabilityDescriptor: d, AccessStatus: status})
		rows[len(rows)-1].DisabledReason = reason
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].ProviderID != rows[j].ProviderID {
			return rows[i].ProviderID < rows[j].ProviderID
		}
		return rows[i].CapabilityID < rows[j].CapabilityID
	})
	return rows
}

// InventoryResult ist das capabilities_list-Payload im Registry-Modus.
type InventoryResult struct {
	Items []InventoryRow `json:"items"`
}
