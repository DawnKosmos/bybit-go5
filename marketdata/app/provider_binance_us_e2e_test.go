package app_test

// Binance.US-Abnahme (parametrisierter Adapter): eigene Provider-ID,
// eigene Capability-IDs, eigener Endpunkt. WHY Registry mit beiden
// Binance-Instanzen +.fail-closed-Servern: beweist, dass identische
// Börsensymbole nicht vermischt werden und kein Aufruf an
// api.binance.com oder api.bybit.com geht (Plan §4.5 Isolation).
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

func binanceFixtureServer(t *testing.T, start time.Time, calls *int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls++
		switch r.URL.Path {
		case "/api/v3/exchangeInfo":
			_ = json.NewEncoder(w).Encode(map[string]any{"symbols": []any{
				map[string]any{"symbol": "ADAUSDT", "status": "TRADING", "baseAsset": "ADA", "quoteAsset": "USDT"},
			}})
		case "/api/v3/klines":
			ms := start.UnixMilli()
			_ = json.NewEncoder(w).Encode([]any{
				[]any{ms, "0.5", "0.6", "0.4", "0.55", "10", ms + 59999, "5.5", "2", "5", "0", "0"},
				[]any{ms + 60000, "0.55", "0.7", "0.5", "0.6", "12", ms + 119999, "7.2", "3", "6", "0", "0"},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func TestBinanceUSRegistryEndToEndIsolated(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	bybitCalls, binanceComCalls, binanceUSCalls := 0, 0, 0
	bybitSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bybitCalls++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bybitSrv.Close()
	comSrv := binanceFixtureServer(t, start, &binanceComCalls)
	defer comSrv.Close()
	usSrv := binanceFixtureServer(t, start, &binanceUSCalls)
	defer usSrv.Close()

	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	bnCom := &binance.Adapter{BaseURL: comSrv.URL}
	bnUS := &binance.Adapter{BaseURL: usSrv.URL, ProviderID: binance.BinanceUSProviderID}
	reg := app.NewProviderRegistry()
	for _, a := range []app.ProviderAdapter{bnCom, bnUS} {
		if err := reg.Register(a); err != nil {
			t.Fatal(err)
		}
	}
	capUS := binance.BinanceUSProviderID + ".spot.bars.pt1m"
	if !reg.IsBoundSpotCapability(binance.BinanceUSProviderID, capUS) {
		t.Fatalf("binance.us bars capability not bound for bounded backfill")
	}
	inv := reg.Inventory("", "", "bars")
	providers := map[string]bool{}
	for _, row := range inv {
		providers[row.ProviderID] = true
		if row.ProviderID == binance.BinanceUSProviderID && row.LiveStatus == "PASS" {
			t.Fatalf("Binance.US must not inherit B2 live PASS: %+v", row)
		}
	}
	if !providers["binance"] || !providers[binance.BinanceUSProviderID] {
		t.Fatalf("inventory missing binance or binance.us: %+v", inv)
	}

	clock := app.FixtureClock{T: start.Add(2 * time.Hour)}
	svc := app.NewService(clock)
	svc.Providers = reg
	svc.Audit, svc.Jobs, svc.Coverage, svc.Catalog, svc.Snapshot = st, st, st, st, st
	svc.Artifacts, svc.ExportPlans, svc.CuratePlans, svc.Recipes = st, st, st, st
	svc.ParquetWriter = storage.WriteBarsParquet
	svc.Worker = &app.Worker{
		Store: st, Fetcher: bnCom, Publisher: st, Clock: clock,
		Synchronous: true, Sleep: func(time.Duration) {},
		FetcherFor: func(providerID string) app.JobFetcher {
			switch providerID {
			case "binance":
				return bnCom
			case binance.BinanceUSProviderID:
				return bnUS
			}
			return nil
		},
		DiscoverFor: func(providerID string) (func() ([]app.InstrumentInfo, error), error) {
			switch providerID {
			case "binance":
				return bnCom.SpotInstruments, nil
			case binance.BinanceUSProviderID:
				return bnUS.SpotInstruments, nil
			}
			return nil, nil
		},
	}
	actor := app.Actor{ID: "actor_bnus", Rights: map[string]bool{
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

	inst := dispatch("instruments_list", map[string]any{
		"providerId": binance.BinanceUSProviderID, "capabilityId": capUS, "discoveryVersion": "local",
	}).(app.InstrumentsResult)
	if len(inst.Items) != 1 || inst.Items[0].ProviderID != binance.BinanceUSProviderID ||
		inst.Items[0].CapabilityID != capUS || inst.Items[0].InstrumentID != "instr_binance_us_ADAUSDT" {
		t.Fatalf("stamped binance.us instruments=%+v", inst.Items)
	}
	sid := inst.Items[0].InstrumentID

	plan := dispatch("fetch_plan", map[string]any{
		"seriesIds": []any{sid}, "providerId": binance.BinanceUSProviderID, "capabilityId": capUS,
		"mode": "backfill", "reason": "expliziter Testabruf", "discoveryVersion": "local",
		"range":  map[string]any{"start": domain.FormatUTC(start), "end": domain.FormatUTC(start.Add(2 * time.Minute))},
		"budget": map[string]any{"maxRequests": 10, "maxBytes": 1 << 20},
	}).(app.Plan)
	if len(plan.Series) != 1 || plan.Series[0].ProviderID != binance.BinanceUSProviderID || !plan.Feasible || len(plan.Series[0].Fetch) == 0 {
		t.Fatalf("bound binance.us plan=%+v warnings=%v", plan, plan.Warnings)
	}
	job := dispatch("fetch_start", map[string]any{
		"planId": plan.ID, "planHash": plan.Hash, "idempotencyKey": "bnus_e2e_1",
	}).(app.Job)
	if job.ProviderID != binance.BinanceUSProviderID || job.State != app.JobSucceeded {
		t.Fatalf("job=%+v", job)
	}
	covRes := dispatch("coverage_get", map[string]any{
		"seriesIds": []any{sid}, "discoveryVersion": "local",
		"range": map[string]any{"start": domain.FormatUTC(start), "end": domain.FormatUTC(start.Add(2 * time.Minute))},
	}).(app.CoverageResult)
	if len(covRes.Items) != 1 || covRes.Items[0].ObservedSlots != 2 {
		t.Fatalf("coverage=%+v", covRes)
	}
	if !strings.Contains(sid, "instr_binance_us_") || binanceUSCalls < 2 {
		t.Fatalf("expected Binance.US discovery + klines, got %d", binanceUSCalls)
	}
	if bybitCalls != 0 || binanceComCalls != 0 {
		t.Fatalf("isolated E2E leaked calls: bybit=%d binance.com=%d", bybitCalls, binanceComCalls)
	}
}
