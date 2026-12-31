package acceptance_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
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
	srv, fake := startMillionBarFixture(t)
	post := func(op string, params map[string]any) (time.Duration, int) {
		b, _ := json.Marshal(params)
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/"+op, bytes.NewBuffer(b))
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
		"snapshotId": benchSnap, "seriesIds": []any{benchSeries}, "range": rng(0, 200),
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
p95 der lokalen Auswahlreaktion: siehe Abschnitt „Sichtbare Browserfahrt“
(Chromium, DISPLAY=:0), sofern E8C_BROWSER=1 ausgeführt.
`, benchBars, benchBars/benchChunk, benchChunk, benchCatalog, benchWarmup,
		float64(coldChart.Microseconds())/1000, float64(coldBytes), p95Chart,
		status(p95Chart, 500),
		benchCatalog, float64(coldCatalog.Microseconds())/1000, float64(catalogBytes), p95Catalog,
		status(p95Catalog, 100))
	// WHY temp by default (task 08): a standard test run must leave the
	// git working tree unchanged. The versioned report is rewritten only
	// on explicit opt-in (E8C_WRITE_REPORT=1).
	out := filepath.Join(t.TempDir(), "A8-messbericht.md")
	if os.Getenv("E8C_WRITE_REPORT") == "1" {
		out = filepath.Join("..", "..", "docs", "round-two", "A8-messbericht.md")
	}
	// WHY preserve: the visible-browser section is appended by the CDP
	// harness; regenerating server numbers must not erase its evidence.
	if prev, err := os.ReadFile(out); err == nil {
		const marker = "<!-- E8C-BROWSER -->\n"
		if i := bytes.Index(prev, []byte(marker)); i >= 0 {
			report += string(prev[i:])
		}
	}
	if err := os.WriteFile(out, []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("E8C_WRITE_REPORT") != "1" {
		t.Logf("perf report written to temp file %s (set E8C_WRITE_REPORT=1 to update the versioned report)", out)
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
