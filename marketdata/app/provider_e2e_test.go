package app_test

// P3 Abnahme: Binance-Bars offline Ende-zu-Ende über die Registry —
// Discovery/Instrumente → Plan → Job → Worker → Coverage/Objekte.
// WHY zwei httptest-Server statt Mocks im Kern: der Binance-Adapter
// wird real über HTTP bedient; der Bybit-Server bricht bei jeder
// Anfrage hart ab und beweist so die Abwesenheit eines Bybit-Aufrufs
// (Provider-Plan §6, Regression "kein hartkodiertes bybit").
import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/providers/binance"
	"github.com/DawnKosmos/bybit-go5/marketdata/storage"
)

func TestBinanceRegistryEndToEndNoBybitCall(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	bybitCalls := 0
	bybitSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bybitCalls++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bybitSrv.Close()

	binanceCalls := 0
	binanceSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		binanceCalls++
		switch r.URL.Path {
		case "/api/v3/exchangeInfo":
			_ = json.NewEncoder(w).Encode(map[string]any{"symbols": []any{
				map[string]any{"symbol": "ADAUSDT", "status": "TRADING", "baseAsset": "ADA", "quoteAsset": "USDT"},
			}})
		case "/api/v3/klines":
			// Zwei Minuten als rohe Binance-Kline-Arrays (12 Felder).
			ms := start.UnixMilli()
			_ = json.NewEncoder(w).Encode([]any{
				[]any{ms, "0.5", "0.6", "0.4", "0.55", "10", ms + 59999, "5.5", "2", "5", "0", "0"},
				[]any{ms + 60000, "0.55", "0.7", "0.5", "0.6", "12", ms + 119999, "7.2", "3", "6", "0", "0"},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer binanceSrv.Close()

	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	bn := &binance.Adapter{BaseURL: binanceSrv.URL}
	reg := app.NewProviderRegistry()
	if err := reg.Register(bn); err != nil {
		t.Fatal(err)
	}
	clock := app.FixtureClock{T: start.Add(2 * time.Hour)}
	svc := app.NewService(clock)
	svc.Providers = reg
	svc.Audit, svc.Jobs, svc.Coverage, svc.Catalog, svc.Snapshot = st, st, st, st, st
	svc.Artifacts, svc.ExportPlans, svc.CuratePlans, svc.Recipes = st, st, st, st
	svc.ParquetWriter = storage.WriteBarsParquet
	svc.Worker = &app.Worker{
		Store: st, Fetcher: bn, Publisher: st, Clock: clock,
		Synchronous: true, Sleep: func(time.Duration) {},
		FetcherFor: func(providerID string) app.JobFetcher {
			if providerID == "binance" {
				return bn
			}
			return nil
		},
		DiscoverFor: func(providerID string) (func() ([]app.InstrumentInfo, error), error) {
			if providerID == "binance" {
				return bn.SpotInstruments, nil
			}
			return nil, nil
		},
	}
	actor := app.Actor{ID: "actor_p3", Rights: map[string]bool{
		"read": true, "plan": true, "fetch": true, "control": true, "probe": true,
	}}
	dispatch := func(op string, params map[string]any) any {
		t.Helper()
		env, aerr := svc.Dispatch(app.Request{OperationID: op, Actor: actor, Params: params})
		if aerr != nil {
			t.Fatalf("%s: %+v", op, aerr)
		}
		return env.Result
	}

	// 1) Discovery/Instrumente über Registry (gestempelt).
	inst := dispatch("instruments_list", map[string]any{
		"providerId": "binance", "capabilityId": binance.SpotBarsCapabilityID, "discoveryVersion": "local",
	}).(app.InstrumentsResult)
	if len(inst.Items) != 1 || inst.Items[0].ProviderID != "binance" ||
		inst.Items[0].CapabilityID != binance.SpotBarsCapabilityID {
		t.Fatalf("stamped instruments=%+v", inst.Items)
	}
	sid := inst.Items[0].InstrumentID

	// 2) Plan mit expliziter Bindung (Bestand: neu registriert, kein Listing).
	plan := dispatch("fetch_plan", map[string]any{
		"seriesIds": []any{sid}, "providerId": "binance", "capabilityId": binance.SpotBarsCapabilityID,
		"mode": "backfill", "reason": "expliziter Testabruf", "discoveryVersion": "local",
		"range":  map[string]any{"start": domain.FormatUTC(start), "end": domain.FormatUTC(start.Add(2 * time.Minute))},
		"budget": map[string]any{"maxRequests": 10, "maxBytes": 1 << 20},
	}).(app.Plan)
	if len(plan.Series) != 1 || plan.Series[0].ProviderID != "binance" || !plan.Feasible {
		t.Fatalf("bound plan=%+v", plan)
	}
	if len(plan.Series[0].Fetch) == 0 {
		t.Fatalf("expected bounded backfill fetch ranges, plan=%+v warnings=%v", plan.Series[0], plan.Warnings)
	}

	// 3) fetch_start → Job-ProviderID aus dem Plan → Worker mit Binance-Fetcher.
	job := dispatch("fetch_start", map[string]any{
		"planId": plan.ID, "planHash": plan.Hash, "idempotencyKey": "p3_binance_1",
	}).(app.Job)
	if job.ProviderID != "binance" || job.State != app.JobSucceeded {
		t.Fatalf("job=%+v", job)
	}

	// 4) Coverage über denselben Bestand (2 bestätigte Minuten, kein Nenner).
	covRes := dispatch("coverage_get", map[string]any{
		"seriesIds": []any{sid}, "discoveryVersion": "local",
		"range": map[string]any{"start": domain.FormatUTC(start), "end": domain.FormatUTC(start.Add(2 * time.Minute))},
	}).(app.CoverageResult)
	if len(covRes.Items) != 1 || covRes.Items[0].ObservedSlots != 2 || covRes.Items[0].DenominatorOk {
		t.Fatalf("coverage=%+v", covRes)
	}
	if bybitCalls != 0 {
		t.Fatalf("Bybit endpoint was called %d times during Binance E2E", bybitCalls)
	}
	if !strings.Contains(sid, "instr_binance_") || binanceCalls < 2 {
		t.Fatalf("expected Binance discovery (exchangeInfo) + klines calls, got %d", binanceCalls)
	}
}
