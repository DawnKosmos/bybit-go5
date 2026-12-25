package acceptance_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/dashboard"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/storage"
	"github.com/DawnKosmos/bybit-go5/marketdata/transport"
)

// E8c measurement fixture (05): really 1,000,000 bars and 10,000
// catalogue entries — never a scaled-down substitute. Reports server
// time (Go), transfer bytes and p95 nearest rank; browser render time
// stays NOT_RUN without a headless-browser harness.
const (
	benchBars    = 1_000_000
	benchCatalog = 10_000
	benchWarmup  = 30
)

func nearestRankP95(xs []float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	rank := int(math.Ceil(0.95 * float64(len(s))))
	if rank < 1 {
		rank = 1
	}
	if rank > len(s) {
		rank = len(s)
	}
	return s[rank-1]
}

func TestE8cMillionBarMeasurementAndNoProviderTraffic(t *testing.T) {
	if testing.Short() {
		t.Skip("1M-bar measurement requires full run")
	}
	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.RegisterInstrument("series_1", "BTCUSDT", t0); err != nil {
		t.Fatal(err)
	}
	// WHY 10k bars per partition (02/05): a 200-point chart selects
	// one or two partitions instead of decoding 100k rows. Total stays
	// exactly 1,000,000 bars — no scaled-down fixture.
	const chunk = 10_000
	start := t0
	for off := 0; off < benchBars; off += chunk {
		bars := make([]domain.Bar, 0, chunk)
		for i := off; i < off+chunk; i++ {
			at := start.Add(time.Duration(i) * time.Minute)
			bars = append(bars, domain.Bar{
				SeriesID: "series_1", OpenTime: at, EndExclusive: at.Add(time.Minute),
				Open: "100", High: "101", Low: "99", Close: "100.5", Volume: "1", Turnover: "100.5",
				Presence: map[string]domain.Presence{
					"open": domain.Present, "high": domain.Present, "low": domain.Present,
					"close": domain.Present, "volume": domain.Present, "turnover": domain.Present,
				},
				Final: true, InstrumentVersion: 1, RawRef: "raw", RowPos: at.UnixMilli(),
			})
		}
		var buf bytes.Buffer
		if err := storage.WriteBarsParquet(&buf, bars); err != nil {
			t.Fatal(err)
		}
		h, err := st.PutBytes(buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		if err := st.RegisterBarsObject("series_1", h, bars[0].OpenTime, bars[len(bars)-1].EndExclusive); err != nil {
			t.Fatal(err)
		}
		if _, err := st.DB.Exec(`INSERT INTO manifests(manifest_id,snapshot_id,checkpoint,created_at) VALUES(?,?,?,?)`,
			fmt.Sprintf("mf_%d", off/chunk), "snap_1m", "cur", "2026-01-01T00:00:00Z"); err != nil {
			t.Fatal(err)
		}
		if _, err := st.DB.Exec(`INSERT INTO manifest_entries(manifest_id,hash,position) VALUES(?,?,0)`,
			fmt.Sprintf("mf_%d", off/chunk), h); err != nil {
			t.Fatal(err)
		}
	}
	// 10,000 catalogue objects.
	for i := 0; i < benchCatalog; i++ {
		h := fmt.Sprintf("%064x", i+1)
		if _, err := st.DB.Exec(`INSERT OR IGNORE INTO objects(hash,nbytes,created_at) VALUES(?,?,?)`,
			h, 1024, "2026-01-01T00:00:00Z"); err != nil {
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
	svc.Audit = st
	svc.Worker = &app.Worker{Store: st, Fetcher: fake, Publisher: st, Clock: clock}
	actor := app.Actor{ID: "actor_ui", Rights: map[string]bool{"read": true, "plan": true}}
	uiHandler, err := dashboard.NewHandler("/ui/")
	if err != nil {
		t.Fatal(err)
	}
	apiHandler := transport.NewSecureHandler(svc, func(*http.Request) app.Actor { return actor },
		transport.HandlerOptions{AllowedHosts: []string{"127.0.0.1:1"}, CSRFToken: "tok"})
	mux := http.NewServeMux()
	mux.Handle("/ui/", uiHandler)
	mux.Handle("/api/v1/", apiHandler)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	post := func(op string, params map[string]any) (time.Duration, int) {
		b, _ := json.Marshal(params)
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/"+op, bytes.NewBuffer(b))
		req.Host = "127.0.0.1:1"
		req.Header.Set("X-CSRF-Token", "tok")
		t1 := time.Now()
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		elapsed := time.Since(t1)
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("%s: %d %s", op, resp.StatusCode, body)
		}
		return elapsed, len(body)
	}
	chartReq := map[string]any{
		"snapshotId": "snap_1m", "seriesIds": []any{"series_1"}, "range": rng(0, 200),
		"timeAxis": "event", "raster": "PT1M", "pointBudget": 200.0,
	}
	catalogReq := map[string]any{}
	coldChart, coldBytes := post("chart_get", chartReq)
	coldCatalog, catalogBytes := post("catalog_list", catalogReq)
	chartTimes, catalogTimes := []float64{}, []float64{}
	for i := 0; i < benchWarmup; i++ {
		d, _ := post("chart_get", chartReq)
		chartTimes = append(chartTimes, float64(d.Microseconds())/1000)
		d2, _ := post("catalog_list", catalogReq)
		catalogTimes = append(catalogTimes, float64(d2.Microseconds())/1000)
	}
	p95Chart := nearestRankP95(chartTimes)
	p95Catalog := nearestRankP95(catalogTimes)
	// Dashboard start must never contact the provider.
	resp, err := http.Get(srv.URL + "/ui/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if fake.calls != 0 {
		t.Fatalf("dashboard triggered %d provider calls", fake.calls)
	}
	report := fmt.Sprintf(`# A8 · Messbericht (E8c, Serverzeit)

Referenzumgebung: Linux amd64, Go 1.27.5, Node 26.13.1, statischer
Vite-Build (lokale Assets, keine Fremdaufrufe).
Fixture: %d echte Bars in %d Parquet-Partitionen à %d Bars, %d
Katalogeinträge, %d warme Wiederholungen, p95 nach Nearest Rank.
Kein Providerverkehr.

| Messung | Kalt | p95 warm | Ziel (05) | Status |
|---|---|---|---|---|
| chart_get (200 Punkte, 1 Mio. Bars Bestand) | %.2f ms (%.0f B) | %.2f ms | < 500 ms | %s |
| catalog_list (%d Einträge) | %.2f ms (%.0f B) | %.2f ms | < 100 ms Auswahl | %s |

Browser-Rendering, Kaltstart < 2 s, 10 Mount/Unmount-Zyklen und
p95 der lokalen Auswahlreaktion: NOT_RUN (kein Headless-Browser in der
Abnahmeumgebung). Leistungsabnahme für die UI bleibt daher offen;
Serverzeit ist mit Partition-Pruning gemessen (02/05).
`, benchBars, benchBars/chunk, chunk, benchCatalog, benchWarmup,
		float64(coldChart.Microseconds())/1000, float64(coldBytes), p95Chart,
		status(p95Chart, 500),
		benchCatalog, float64(coldCatalog.Microseconds())/1000, float64(catalogBytes), p95Catalog,
		status(p95Catalog, 100))
	out := filepath.Join("..", "..", "docs", "round-two", "A8-messbericht.md")
	if err := os.WriteFile(out, []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("chart cold=%.2fms p95=%.2fms catalog cold=%.2fms p95=%.2fms",
		float64(coldChart.Microseconds())/1000, p95Chart,
		float64(coldCatalog.Microseconds())/1000, p95Catalog)
}

func status(ms, limit float64) string {
	if ms < limit {
		return "PASS"
	}
	return "FAIL"
}
