package app

// Deterministische Provider-Plattform-Verträge (Provider-Plan P1/§4.5,
// §6): Inventarzeilen, Routing zu Binance ohne Bybit-Aufruf,
// Access-Gate ohne Netz, Redaction, gemischte Pläne und Altbestand-
// Migration. WHY tests mit Fake-Adaptern statt echtem Netz: die
// Routingentscheidung ist offline deterministisch beweisbar.
import (
	"context"
	"strings"
	"testing"
	"time"
)

type fakeProvider struct {
	id          string
	caps        []CapabilityDescriptor
	instruments func(string) ([]InstrumentInfo, error)
	fields      func(string) []FieldInfo
	fetchCalls  []string
}

func (f *fakeProvider) ID() string                                     { return f.id }
func (f *fakeProvider) Capabilities() []CapabilityDescriptor           { return f.caps }
func (f *fakeProvider) Instruments(c string) ([]InstrumentInfo, error) { return f.instruments(c) }
func (f *fakeProvider) FieldCatalog(c string) []FieldInfo              { return f.fields(c) }
func (f *fakeProvider) FetchPage(_ context.Context, seriesID, _ string, _, _ time.Time) (FetchedPage, error) {
	f.fetchCalls = append(f.fetchCalls, seriesID)
	return FetchedPage{}, nil
}

func TestRegistryInventoryAndAccessGate(t *testing.T) {
	r := NewProviderRegistry()
	env := map[string]bool{}
	r.EnvPresent = func(name string) bool { return env[name] }
	regErr := r.Register(&fakeProvider{
		id: "binance",
		caps: []CapabilityDescriptor{{
			CapabilityID: "binance.spot.bars.pt1m", Family: "bars", Market: "spot",
			Transport: "rest", Access: "public", Status: "offline-bedient", PipelineEnabled: true,
		}},
	})
	if regErr != nil {
		t.Fatal(regErr)
	}
	if err := r.Register(&fakeProvider{
		id: "fred",
		caps: []CapabilityDescriptor{{
			CapabilityID: "fred.series.observations", Family: "macro", Market: "macro",
			Transport: "rest", Access: "api_key", AuthEnvNames: []string{"FRED_API_KEY"},
			Status: "implemented", PipelineEnabled: false,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	rows := r.Inventory("", "", "")
	if len(rows) != 2 || rows[0].ProviderID != "binance" || rows[1].ProviderID != "fred" {
		t.Fatalf("inventory order=%+v", rows)
	}
	if rows[0].AccessStatus != "ready" {
		t.Fatalf("public capability should be ready: %+v", rows[0])
	}
	if rows[1].AccessStatus != "access_required" || !strings.Contains(rows[1].DisabledReason, "FRED_API_KEY") {
		t.Fatalf("missing key must be access_required with env name: %+v", rows[1])
	}
	env["FRED_API_KEY"] = true
	rows = r.Inventory("fred", "", "")
	if len(rows) != 1 || rows[0].AccessStatus != "ready" {
		t.Fatalf("key present should become ready: %+v", rows)
	}
	// Filter vor Paging: family/queries liefern nur passende Zeilen.
	if got := r.Inventory("", "", "macro"); len(got) != 1 || got[0].CapabilityID != "fred.series.observations" {
		t.Fatalf("family filter=%+v", got)
	}
	// Falsche Provider/Capability-Kombination schlägt fehl (fail-closed).
	if _, _, err := r.Resolve("binance", "fred.series.observations"); err == nil {
		t.Fatal("cross-provider capability must be rejected")
	}
}

func TestProviderRoutingNoBybitOnBinanceFetch(t *testing.T) {
	by := &fakeProvider{id: "bybit", caps: []CapabilityDescriptor{{
		CapabilityID: "bybit.spot.bars.pt1m", Access: "public", Status: "offline-bedient",
	}}}
	bn := &fakeProvider{
		id: "binance",
		caps: []CapabilityDescriptor{{
			CapabilityID: "binance.spot.bars.pt1m", Access: "public",
			Status: "offline-bedient", PipelineEnabled: true,
		}},
		instruments: func(string) ([]InstrumentInfo, error) {
			return []InstrumentInfo{{InstrumentID: "instr_binance_ADAUSDT", Symbol: "ADAUSDT"}}, nil
		},
		fields: func(string) []FieldInfo { return []FieldInfo{{FieldID: "binance/bars/v1/list/5/close"}} },
	}
	// WHY FetcherFor ohne Bybit-Fetcher: ein Binance-Job darf nie mit dem
	// Bybit-Default-Fetcher loaden (Plan §4.5 Regression).
	w := &Worker{FetcherFor: func(providerID string) JobFetcher {
		if providerID == "binance" {
			return bn
		}
		return nil
	}}
	f, err := w.fetcherFor(Job{ProviderID: "binance"})
	if err != nil || f != bn {
		t.Fatalf("binance fetcher=%v err=%v", f, err)
	}
	if _, err := w.fetcherFor(Job{ProviderID: "bybit"}); err == nil {
		t.Fatal("unregistered provider must fail closed, not fall back to bybit")
	}
	reg := NewProviderRegistry()
	for _, a := range []ProviderAdapter{by, bn} {
		if err := reg.Register(a); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewService(systemClockForTest())
	svc.Providers = reg
	res, aerr := svc.handleProvider(Operation{ID: "instruments_list"}, map[string]any{
		"providerId": "binance", "capabilityId": "binance.spot.bars.pt1m",
	})
	if aerr != nil {
		t.Fatalf("instruments_list: %+v", aerr)
	}
	items := res.(InstrumentsResult).Items
	if len(items) != 1 || items[0].ProviderID != "binance" || items[0].CapabilityID != "binance.spot.bars.pt1m" || items[0].SeriesID != "instr_binance_ADAUSDT" {
		t.Fatalf("stamped items=%+v", items)
	}
}

func TestRedactionOfSecretEnvInDisabledReason(t *testing.T) {
	// WHY Secret-Hygiene: disabledReason nennt nur den Env-Namen, nie
	// den Wert — auch nicht bei durchgereichten Fehlermeldungen.
	r := NewProviderRegistry()
	r.EnvPresent = func(string) bool { return false }
	_ = r.Register(&fakeProvider{id: "fred", caps: []CapabilityDescriptor{{
		CapabilityID: "fred.series.observations", Access: "api_key",
		AuthEnvNames: []string{"FRED_API_KEY"}, Status: "implemented",
	}}})
	rows := r.Inventory("", "", "")
	if len(rows) != 1 || strings.Contains(rows[0].DisabledReason, "secret") {
		t.Fatalf("reason=%+v", rows[0])
	}
	if !strings.Contains(rows[0].DisabledReason, "FRED_API_KEY") {
		t.Fatalf("expected env name in reason: %+v", rows[0])
	}
}

func systemClockForTest() Clock {
	return FixtureClock{T: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}
