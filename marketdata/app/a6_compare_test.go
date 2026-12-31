package app_test

import (
	"strconv"
	"testing"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/storage"
)

// compare_get acceptance (A6): matched buckets, exact diffs, Pearson.

func TestCompareMatchedDiffAndPearson(t *testing.T) {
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
	if err := r.store.RegisterInstrument("series_2", "ETHUSDT", t0); err != nil {
		t.Fatal(err)
	}
	closesA := []string{"100", "110", "121", "145.2"}
	closesB := []string{"200", "210", "231", "277.2", "332.64"}
	setClose := func(i int, b *domain.Bar, closes []string) {
		b.Close = closes[i]
		b.Open, b.High, b.Low = closes[i], closes[i], closes[i]
	}
	barsA := barsRange("series_1", 0, 4, func(i int, b *domain.Bar) { setClose(i, b, closesA) })
	barsB := barsRange("series_2", 0, 5, func(i int, b *domain.Bar) { setClose(i, b, closesB) })
	if _, err := r.store.PublishBarsPage("jobA", "series_1", "snap_cmp", "cur", barsA, []byte(`{"list":[]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.store.PublishBarsPage("jobB", "series_2", "snap_cmp", "cur", barsB, []byte(`{"list":[]}`)); err != nil {
		t.Fatal(err)
	}
	env, aerr := r.dispatch("compare_get", map[string]any{
		"snapshotId": "snap_cmp", "seriesIds": []any{"series_1", "series_2"}, "range": rangeParams(0, 6),
		"timeAxis": "event", "metricIds": []any{"price-max", "returns-correlation"},
	})
	if aerr != nil {
		t.Fatalf("compare: %+v", aerr)
	}
	var res struct {
		Matched    int `json:"matchedCount"`
		UnmatchedA int `json:"unmatchedA"`
		UnmatchedB int `json:"unmatchedB"`
		Rows       []struct {
			MetricID string  `json:"metricId"`
			ValueA   any     `json:"valueA"`
			ValueB   any     `json:"valueB"`
			Diff     *string `json:"diff"`
			Reason   *string `json:"reason"`
		} `json:"rows"`
	}
	decodeInto(t, env.Result, &res)
	if res.Matched != 4 || res.UnmatchedA != 0 || res.UnmatchedB != 1 {
		t.Fatalf("matched=%d unmatchedA=%d unmatchedB=%d", res.Matched, res.UnmatchedA, res.UnmatchedB)
	}
	byID := map[string]struct {
		ValueA any
		ValueB any
		Diff   *string
		Reason *string
	}{}
	for _, row := range res.Rows {
		byID[row.MetricID] = struct {
			ValueA any
			ValueB any
			Diff   *string
			Reason *string
		}{row.ValueA, row.ValueB, row.Diff, row.Reason}
	}
	if byID["price-max"].Diff == nil || *byID["price-max"].Diff != "-187.44" {
		t.Fatalf("price-max diff=%v (A=%v B=%v)", byID["price-max"].Diff, byID["price-max"].ValueA, byID["price-max"].ValueB)
	}
	pv, ok := byID["returns-correlation"].ValueB.(string)
	if !ok {
		t.Fatalf("pearson missing: %+v", byID["returns-correlation"])
	}
	f, err := strconv.ParseFloat(pv, 64)
	if err != nil || f < 0.5 || f > 1 {
		t.Fatalf("pearson=%s err=%v", pv, err)
	}
	// Exactly two series required.
	_, aerr = r.dispatch("compare_get", map[string]any{
		"snapshotId": "snap_cmp", "seriesIds": []any{"series_1"}, "range": rangeParams(0, 6),
		"timeAxis": "event", "metricIds": []any{"price-max"},
	})
	if aerr == nil || aerr.Code != domain.ErrInvalidInput {
		t.Fatalf("one series: %+v", aerr)
	}
}
