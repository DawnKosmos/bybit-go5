package app_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/storage"
)

// a6Rig wires the A6 ports (curate plans, recipes, ML writer) onto the
// standard rig and seeds one snapshot "snap_a6".
func a6Rig(t *testing.T, bars []domain.Bar) *rig {
	t.Helper()
	r := newRig(t)
	r.svc.Snapshot = r.store
	r.svc.Artifacts = r.store
	r.svc.ExportPlans = r.store
	r.svc.CuratePlans = r.store
	r.svc.Recipes = r.store
	r.svc.ParquetWriter = storage.WriteBarsParquet
	r.svc.MLWriter = storage.WriteMLParquet
	r.svc.Catalog = r.store
	for _, right := range []string{"sample", "export", "curate", "compute"} {
		r.actor.Rights[right] = true
	}
	if _, err := r.store.PublishBarsPage("seedjob", bars[0].SeriesID, "snap_a6", "cur", bars, []byte(`{"retCode":0,"result":{"list":[]}}`)); err != nil {
		t.Fatal(err)
	}
	return r
}

func barsRange(series string, startMin, count int, mutate func(i int, b *domain.Bar)) []domain.Bar {
	var bars []domain.Bar
	for i := 0; i < count; i++ {
		b := testBar(series, t0.Add(time.Duration(startMin+i)*time.Minute))
		if mutate != nil {
			mutate(i, &b)
		}
		bars = append(bars, b)
	}
	return bars
}

func decodeInto(t *testing.T, result any, out any) {
	t.Helper()
	b, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		t.Fatalf("decode: %v (%s)", err, b)
	}
}

func TestProfileMetricsDistributionAndHonestNulls(t *testing.T) {
	closes := []string{"10", "20", "30", "40", "50"}
	bars := barsRange("series_1", 0, 5, func(i int, b *domain.Bar) {
		b.Close = closes[i]
		b.Open, b.High, b.Low = closes[i], closes[i], closes[i]
		b.Volume = fmt.Sprint(i + 1)
	})
	r := a6Rig(t, bars)
	env, aerr := r.dispatch("profile_get", map[string]any{
		"snapshotId": "snap_a6", "seriesIds": []any{"series_1"}, "range": rangeParams(0, 5),
		"timeAxis":  "event",
		"metricIds": []any{"price-min", "price-p50", "price-p95", "price-max", "volume-p50", "latency-median-ms", "return-volatility"},
		"groupBy":   "series",
	})
	if aerr != nil {
		t.Fatalf("profile_get: %+v", aerr)
	}
	var res struct {
		Rows []struct {
			MetricID string  `json:"metricId"`
			Value    any     `json:"value"`
			Reason   *string `json:"reason"`
		} `json:"rows"`
	}
	decodeInto(t, env.Result, &res)
	byID := map[string]any{}
	reasons := map[string]string{}
	for _, row := range res.Rows {
		byID[row.MetricID] = row.Value
		if row.Reason != nil {
			reasons[row.MetricID] = *row.Reason
		}
	}
	want := map[string]any{
		"price-min": "10", "price-p50": "30", "price-p95": "50", "price-max": "50", "volume-p50": "3",
	}
	for id, w := range want {
		if byID[id] != w {
			t.Fatalf("%s=%v want %s", id, byID[id], w)
		}
	}
	if byID["latency-median-ms"] != nil || !strings.Contains(reasons["latency-median-ms"], "no publication/receipt") {
		t.Fatalf("latency must be honest null: value=%v reason=%q", byID["latency-median-ms"], reasons["latency-median-ms"])
	}
	// Constant closes (100.5) after mutation? closes vary here; returns
	// are ln2, ln1.5, ln(4/3), ln1.25 — volatility must be present > 0.
	vol, ok := byID["return-volatility"].(string)
	if !ok || vol == "" || vol == "0" {
		t.Fatalf("return-volatility=%v reason=%q", byID["return-volatility"], reasons["return-volatility"])
	}
}

func TestChartAggregationGapPartialAndLimit(t *testing.T) {
	bars := barsRange("series_1", 0, 4, func(i int, b *domain.Bar) {
		if i == 3 {
			b.OpenTime = t0.Add(3 * time.Minute)
			b.EndExclusive = b.OpenTime.Add(time.Minute)
			b.RowPos = b.OpenTime.UnixMilli()
		}
		if i == 1 {
			b.Final = false
		}
	})
	// bars at minutes 0,1,(gap 2),3
	bars[2].OpenTime = t0.Add(3 * time.Minute)
	bars = append(bars[:2], bars[3])
	r := a6Rig(t, bars)
	chart := func(raster string, budget float64) (app.Envelope, *domain.AppError) {
		return r.dispatch("chart_get", map[string]any{
			"snapshotId": "snap_a6", "seriesIds": []any{"series_1"}, "range": rangeParams(0, 5),
			"timeAxis": "event", "raster": raster, "pointBudget": budget,
		})
	}
	env, aerr := chart("PT1M", 200)
	if aerr != nil {
		t.Fatalf("chart: %+v", aerr)
	}
	var res struct {
		Series []struct {
			Points []map[string]any `json:"points"`
			Gaps   []string         `json:"gapMask"`
			Part   []string         `json:"partialMask"`
			Prov   []string         `json:"provisionalMask"`
		} `json:"series"`
	}
	decodeInto(t, env.Result, &res)
	if len(res.Series) != 1 || len(res.Series[0].Points) != 3 {
		t.Fatalf("points=%+v", res.Series)
	}
	if len(res.Series[0].Gaps) != 1 || res.Series[0].Gaps[0] != "2026-01-01T00:02:00Z" {
		t.Fatalf("gapMask=%v", res.Series[0].Gaps)
	}
	if len(res.Series[0].Prov) != 1 || res.Series[0].Prov[0] != "2026-01-01T00:01:00Z" {
		t.Fatalf("provisionalMask=%v", res.Series[0].Prov)
	}
	// PT3M bucket [0,3): bars 0,1 aggregated; volume sum = 2, partial.
	env3, aerr := chart("PT3M", 200)
	if aerr != nil {
		t.Fatalf("chart PT3M: %+v", aerr)
	}
	var res3 struct {
		Series []struct {
			Points []struct {
				Time   string `json:"time"`
				Volume string `json:"volume"`
			} `json:"points"`
			Part []string `json:"partialMask"`
		} `json:"series"`
	}
	decodeInto(t, env3.Result, &res3)
	if len(res3.Series[0].Points) != 2 || res3.Series[0].Points[0].Volume != "2" {
		t.Fatalf("PT3M points=%+v", res3.Series[0].Points)
	}
	if len(res3.Series[0].Part) != 2 {
		t.Fatalf("both buckets partial expected: %v", res3.Series[0].Part)
	}
	// LIMIT with suggested raster, no silent switch.
	_, aerr = chart("PT1M", 2)
	if aerr == nil || aerr.Code != domain.ErrLimit || !strings.Contains(aerr.Message, "suggested raster PT4M") {
		t.Fatalf("limit: %+v", aerr)
	}
}

type indPoint struct {
	Time   string  `json:"time"`
	Value  *string `json:"value"`
	Reason *string `json:"reason"`
}

func indicatorPoints(t *testing.T, r *rig, period float64, rangeEnd int) []indPoint {
	t.Helper()
	env, aerr := r.dispatch("indicator_get", map[string]any{
		"snapshotId": "snap_a6", "seriesIds": []any{"series_1"}, "range": rangeParams(0, rangeEnd),
		"timeAxis": "event", "raster": "PT1M", "indicatorId": "sma", "indicatorVersion": 1.0,
		"parameters": map[string]any{"period": period},
	})
	if aerr != nil {
		t.Fatalf("indicator: %+v", aerr)
	}
	var res struct {
		Indicators []struct {
			Points []indPoint `json:"points"`
		} `json:"indicators"`
	}
	decodeInto(t, env.Result, &res)
	if len(res.Indicators) != 1 {
		t.Fatalf("indicators=%d", len(res.Indicators))
	}
	return res.Indicators[0].Points
}

func TestSMAWarmupOracleAndBounds(t *testing.T) {
	r := a6Rig(t, barsRange("series_1", 0, 25, nil)) // constant close 100.5
	pts := indicatorPoints(t, r, 20, 25)
	if len(pts) != 25 {
		t.Fatalf("points=%d want 25", len(pts))
	}
	for i := 0; i < 19; i++ {
		if pts[i].Value != nil {
			t.Fatalf("warmup point %d must be null: %s", i, *pts[i].Value)
		}
	}
	if pts[19].Value == nil || *pts[19].Value != "100.5" {
		t.Fatalf("first valid SMA=%v want 100.5", pts[19].Value)
	}
	if pts[19].Time != "2026-01-01T00:20:00Z" {
		t.Fatalf("output time must be candle end: %s", pts[19].Time)
	}
	// Period bounds fail closed.
	for _, period := range []float64{1, 501} {
		_, aerr := r.dispatch("indicator_get", map[string]any{
			"snapshotId": "snap_a6", "seriesIds": []any{"series_1"}, "range": rangeParams(0, 25),
			"timeAxis": "event", "raster": "PT1M", "indicatorId": "sma", "indicatorVersion": 1.0,
			"parameters": map[string]any{"period": period},
		})
		if aerr == nil || aerr.Code != domain.ErrInvalidInput {
			t.Fatalf("period %v: %+v", period, aerr)
		}
	}
}

func TestSMAGapRestartsRun(t *testing.T) {
	var bars []domain.Bar
	for m := 0; m < 32; m++ {
		if m == 10 {
			continue // the gap
		}
		bars = append(bars, testBar("series_1", t0.Add(time.Duration(m)*time.Minute)))
	}
	r := a6Rig(t, bars)
	pts := indicatorPoints(t, r, 20, 32)
	firstValid := ""
	for _, p := range pts {
		if p.Value != nil {
			firstValid = p.Time
			break
		}
	}
	// 20 consecutive buckets after the gap: buckets 12..31 -> valid at
	// bucket end 00:32 (bucket 11 was the gap-reset bucket).
	if firstValid != "2026-01-01T00:32:00Z" {
		t.Fatalf("first valid after gap=%q want 2026-01-01T00:32:00Z (points=%d)", firstValid, len(pts))
	}
}
