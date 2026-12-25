package acceptance_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func bars(series string, minutes []int) []domain.Bar {
	var out []domain.Bar
	for _, m := range minutes {
		t := t0.Add(time.Duration(m) * time.Minute)
		out = append(out, domain.Bar{
			SeriesID: series, OpenTime: t, EndExclusive: t.Add(time.Minute),
			Open: "100", High: "101", Low: "99", Close: "100.5", Volume: "1", Turnover: "100.5",
			Presence: map[string]domain.Presence{
				"open": domain.Present, "high": domain.Present, "low": domain.Present,
				"close": domain.Present, "volume": domain.Present, "turnover": domain.Present,
			},
			Final: true, InstrumentVersion: 1, RawRef: "raw", RowPos: t.UnixMilli(),
		})
	}
	return out
}

func minutes(n int) []int {
	out := make([]int, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, i)
	}
	return out
}

func rng(start, end int) map[string]any {
	return map[string]any{
		"start": domain.FormatUTC(t0.Add(time.Duration(start) * time.Minute)),
		"end":   domain.FormatUTC(t0.Add(time.Duration(end) * time.Minute)),
	}
}

func seed(t *testing.T, r *acceptanceRig, series, snap string, mins []int) {
	t.Helper()
	if _, err := r.store.PublishBarsPage("seed_"+snap, series, snap, "cur",
		bars(series, mins), []byte(`{"retCode":0,"result":{"brandNewField":"keep","list":[]}}`)); err != nil {
		t.Fatal(err)
	}
}

// E1 Normalfall: confirmed instrument, plan via HTTP, start via MCP,
// same snapshot on both channels, quality + SMA(20) over 25 final bars,
// smaller window/partial fields export with offline-identical fingerprint.
func TestE1Normalfall(t *testing.T) {
	r := newAcceptance(t)
	seed(t, r, "series_1", "snap_e1", minutes(25))
	budget := map[string]any{"maxRequests": 100.0, "maxBytes": 536870912.0}
	planReq := map[string]any{
		"seriesIds": []any{"series_1"}, "range": rng(0, 25), "discoveryVersion": "d1",
		"mode": "history", "budget": budget,
	}
	status, body := r.http("fetch_plan", planReq)
	if status != 200 {
		t.Fatalf("HTTP fetch_plan: %d %s", status, body)
	}
	var plan struct {
		PlanID   string `json:"planId"`
		PlanHash string `json:"planHash"`
	}
	decodeResult(t, body, &plan)
	// Start via MCP with the HTTP plan; all 25 bars already final -> 0 requests.
	mres := r.mcp("fetch_start", map[string]any{
		"planId": plan.PlanID, "planHash": plan.PlanHash, "idempotencyKey": "e1_start",
	})
	if mres.Error != nil {
		t.Fatalf("MCP fetch_start: %+v", mres.Error)
	}
	job := mres.Envelope.Result.(app.Job)
	if job.State != app.JobSucceeded || r.fetcher.calls != 0 {
		t.Fatalf("job=%s provider requests=%d", job.State, r.fetcher.calls)
	}
	// Quality profile and SMA(20) over both channels.
	profileReq := map[string]any{
		"snapshotId": "snap_e1", "seriesIds": []any{"series_1"}, "range": rng(0, 25),
		"timeAxis": "event", "metricIds": []any{"slot-coverage"}, "groupBy": "series",
	}
	_, httpProfile := r.http("profile_get", profileReq)
	mcpProfile := r.mcp("profile_get", profileReq)
	if mcpProfile.Error != nil || !strings.Contains(string(httpProfile), `"value":"1"`) ||
		!strings.Contains(string(httpProfile), `"value":"1"`) {
		t.Fatalf("profile HTTP=%s MCP=%+v", httpProfile, mcpProfile.Error)
	}
	indReq := map[string]any{
		"snapshotId": "snap_e1", "seriesIds": []any{"series_1"}, "range": rng(0, 25),
		"timeAxis": "event", "raster": "PT1M", "indicatorId": "sma", "indicatorVersion": 1.0,
		"parameters": map[string]any{"period": 20.0},
	}
	_, httpInd := r.http("indicator_get", indReq)
	mcpInd := r.mcp("indicator_get", indReq)
	if mcpInd.Error != nil || string(httpInd) == "" {
		t.Fatalf("indicator MCP=%+v", mcpInd.Error)
	}
	var ind struct {
		Indicators []struct {
			Points []struct {
				Value *string `json:"value"`
			} `json:"points"`
		} `json:"indicators"`
	}
	decode(t, []byte(resultJSON(t, httpInd)), &ind)
	pts := ind.Indicators[0].Points
	for i := 0; i < 19; i++ {
		if pts[i].Value != nil {
			t.Fatalf("warmup %d must be null", i)
		}
	}
	if pts[19].Value == nil || *pts[19].Value != "100.5" {
		t.Fatalf("SMA(20)=%v", pts[19].Value)
	}
	// Smaller window and partial fields; fingerprint reproducible offline.
	expReq := func() map[string]any {
		return map[string]any{
			"snapshotIds": []any{"snap_e1"}, "profile": "new-csv", "range": rng(5, 15),
			"fieldIds": []any{"openTime", "close"}, "recipe": map[string]any{},
		}
	}
	_, e1 := r.http("export_preview", expReq())
	e2 := r.mcp("export_preview", expReq())
	if e2.Error != nil || !strings.Contains(string(e1), `"fingerprint"`) {
		t.Fatalf("export preview e1=%s MCP=%+v", e1, e2.Error)
	}
	var pv1, pv2 struct {
		Fingerprint string `json:"fingerprint"`
		PlanID      string `json:"planId"`
		PlanHash    string `json:"planHash"`
	}
	decodeResult(t, e1, &pv1)
	b2, _ := json.Marshal(e2.Envelope.Result)
	decode(t, b2, &pv2)
	if pv1.Fingerprint != pv2.Fingerprint {
		t.Fatalf("fingerprint differs across channels: %s vs %s", pv1.Fingerprint, pv2.Fingerprint)
	}
	_, eStart := r.http("export_start", map[string]any{
		"planId": pv1.PlanID, "planHash": pv1.PlanHash, "idempotencyKey": "e1_exp",
	})
	if !strings.Contains(string(eStart), `"artifactHash"`) {
		t.Fatalf("export_start: %s", eStart)
	}
}

// E2 Revision: 02 oracle 4/5 -> 5/5, old chart/export unchanged,
// strict minimum coverage fails only the old export.
func TestE2Revision(t *testing.T) {
	r := newAcceptance(t)
	seed(t, r, "series_1", "snap_v1", []int{0, 1, 3, 4})
	chartReq := map[string]any{
		"snapshotId": "snap_v1", "seriesIds": []any{"series_1"}, "range": rng(0, 5),
		"timeAxis": "event", "raster": "PT1M", "pointBudget": 200.0,
	}
	_, chartHTTP := r.http("chart_get", chartReq)
	mcpChart := r.mcp("chart_get", chartReq)
	b, _ := json.Marshal(mcpChart.Envelope.Result)
	chartV1 := resultJSON(t, chartHTTP)
	if mcpChart.Error != nil || !strings.Contains(chartV1, "2026-01-01T00:02:00Z") ||
		chartV1 != string(b) {
		t.Fatalf("chart parity/gap failed: HTTP=%s MCP=%s", chartV1, b)
	}
	gate := map[string]any{"recipe": map[string]any{"qualityGate": map[string]any{"minCoverage": "1"}}}
	oldExp := map[string]any{
		"snapshotIds": []any{"snap_v1"}, "profile": "new-csv", "range": rng(0, 5),
		"fieldIds": []any{"openTime", "close"}, "recipe": gate["recipe"],
	}
	_, ov := r.http("export_preview", oldExp)
	var ovP struct{ PlanID, PlanHash, QualityDecision string }
	decodeResult(t, ov, &ovP)
	if !strings.HasPrefix(ovP.QualityDecision, "fail") {
		t.Fatalf("old export must fail strict gate: %s", ov)
	}
	_, oStart := r.http("export_start", map[string]any{
		"planId": ovP.PlanID, "planHash": ovP.PlanHash, "idempotencyKey": "e2_old",
	})
	if !strings.Contains(string(oStart), "QUALITY_GATE") {
		t.Fatalf("old export start: %s", oStart)
	}
	// Second snapshot fills the gap; old snapshot and export unchanged.
	seed(t, r, "series_1", "snap_v2", minutes(5))
	if resultJSON(t, chartHTTP) != string(b) {
		t.Fatal("old snapshot chart changed after revision")
	}
	newExp := map[string]any{
		"snapshotIds": []any{"snap_v2"}, "profile": "new-csv", "range": rng(0, 5),
		"fieldIds": []any{"openTime", "close"}, "recipe": gate["recipe"],
	}
	_, nv := r.http("export_preview", newExp)
	var nvP struct{ PlanID, PlanHash, QualityDecision string }
	decodeResult(t, nv, &nvP)
	if nvP.QualityDecision != "pass" {
		t.Fatalf("new export must pass strict gate: %s", nv)
	}
	_, nStart := r.http("export_start", map[string]any{
		"planId": nvP.PlanID, "planHash": nvP.PlanHash, "idempotencyKey": "e2_new",
	})
	if !strings.Contains(string(nStart), `"artifactHash"`) {
		t.Fatalf("new export start: %s", nStart)
	}
}
