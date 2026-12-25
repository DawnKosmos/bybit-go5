package acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/storage"
	"github.com/DawnKosmos/bybit-go5/marketdata/transport"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

type fakeFetcher struct {
	calls     int
	disturbed string // series ID whose second page fails non-retryably
	pages     int
}

func (f *fakeFetcher) FetchPage(ctx context.Context, seriesID, symbol string, start, end time.Time) (app.FetchedPage, error) {
	f.calls++
	var bars []domain.Bar
	for t := start; t.Before(end); t = t.Add(time.Minute) {
		b := domain.Bar{
			SeriesID: seriesID, OpenTime: t, EndExclusive: t.Add(time.Minute),
			Open: "100", High: "101", Low: "99", Close: "100.5", Volume: "1", Turnover: "100.5",
			Presence: map[string]domain.Presence{
				"open": domain.Present, "high": domain.Present, "low": domain.Present,
				"close": domain.Present, "volume": domain.Present, "turnover": domain.Present,
			},
			Final: true, InstrumentVersion: 1, RawRef: "raw", RowPos: t.UnixMilli(),
		}
		bars = append(bars, b)
	}
	return app.FetchedPage{
		Bars:       bars,
		Raw:        []byte(`{"retCode":0,"result":{"brandNewField":"keep","list":[["1767225600000"]]}}`),
		StatusCode: 200,
	}, nil
}

type acceptanceRig struct {
	svc      *app.Service
	store    *storage.Store
	fetcher  *fakeFetcher
	actor    app.Actor
	srv      *httptest.Server
	bridge   transport.MCPBridge
	resolved app.Actor
}

func newAcceptance(t *testing.T) *acceptanceRig {
	t.Helper()
	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	for _, s := range []struct{ id, sym string }{{"series_1", "BTCUSDT"}, {"series_2", "ETHUSDT"}} {
		if err := st.RegisterInstrument(s.id, s.sym, t0); err != nil {
			t.Fatal(err)
		}
	}
	clock := app.FixtureClock{T: t0.Add(2 * time.Hour)}
	svc := app.NewService(clock)
	fake := &fakeFetcher{}
	svc.Jobs = st
	svc.Coverage = st
	svc.Catalog = st
	svc.Snapshot = st
	svc.Artifacts = st
	svc.ExportPlans = st
	svc.CuratePlans = st
	svc.Recipes = st
	svc.Audit = st
	svc.DeletePlans = st
	svc.Maintenance = st
	svc.ParquetWriter = storage.WriteBarsParquet
	svc.MLWriter = storage.WriteMLParquet
	svc.Worker = &app.Worker{
		Store: st, Fetcher: fake, Publisher: st, Clock: clock, Synchronous: true,
		Sleep: func(time.Duration) {},
	}
	rights := map[string]bool{}
	for _, r := range []string{"read", "plan", "fetch", "control", "probe", "sample", "export", "curate", "compute", "diagnose", "report", "delete"} {
		rights[r] = true
	}
	actor := app.Actor{ID: "actor_1", Rights: rights}
	r := &acceptanceRig{svc: svc, store: st, fetcher: fake, actor: actor, resolved: actor}
	r.bridge = transport.MCPBridge{Svc: svc}
	opts := transport.HandlerOptions{
		AllowedHosts: []string{"127.0.0.1:1"}, AllowedOrigins: []string{"http://127.0.0.1:1"}, CSRFToken: "tok",
	}
	r.srv = httptest.NewServer(transport.NewSecureHandler(svc, func(*http.Request) app.Actor { return r.resolved }, opts))
	t.Cleanup(r.srv.Close)
	return r
}

func (r *acceptanceRig) http(op string, params map[string]any) (int, []byte) {
	b, _ := json.Marshal(params)
	req, err := http.NewRequest(http.MethodPost, r.srv.URL+"/api/v1/"+op, bytes.NewBuffer(b))
	if err != nil {
		panic(err)
	}
	req.Host = "127.0.0.1:1"
	req.Header.Set("Origin", "http://127.0.0.1:1")
	req.Header.Set("X-CSRF-Token", "tok")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

func (r *acceptanceRig) mcp(op string, params map[string]any) transport.CallResult {
	return r.bridge.Call(r.actor, op, params)
}

func decode(t *testing.T, data []byte, out any) {
	t.Helper()
	if err := json.Unmarshal(data, out); err != nil {
		t.Fatalf("decode %v: %s", err, data)
	}
}

// decodeResult unwraps the HTTP Envelope.result (MCP returns the result
// directly) so both channels are compared on the same payload shape.
func decodeResult(t *testing.T, data []byte, out any) {
	t.Helper()
	var env struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatalf("envelope %v: %s", err, data)
	}
	if len(env.Result) == 0 {
		t.Fatalf("missing result: %s", data)
	}
	decode(t, env.Result, out)
}

func resultJSON(t *testing.T, data []byte) string {
	t.Helper()
	var env struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatal(err)
	}
	return string(env.Result)
}
