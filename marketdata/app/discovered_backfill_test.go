package app_test

import (
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

func TestDiscoveredSpotBackfillWithoutListingDate(t *testing.T) {
	r := newRig(t)
	const series = "instr_spot_ADAUSDT"
	if err := r.store.RegisterDiscoveredInstruments([]app.InstrumentInfo{{InstrumentID: series, Symbol: "ADAUSDT"}}); err != nil {
		t.Fatal(err)
	}
	params := map[string]any{
		"seriesIds": []any{series}, "range": rangeParams(0, 3), "discoveryVersion": "local",
	}
	if _, err := r.store.PublishBarsPage("j1", series, "snap_first", "cur", barsRange(series, 0, 1, nil), []byte(`{"page":1}`)); err != nil {
		t.Fatal(err)
	}
	checkCoverage := func(wantObserved int, wantComplete bool) {
		t.Helper()
		env, err := r.dispatch("coverage_get", params)
		if err != nil {
			t.Fatal(err)
		}
		var cov app.CoverageResult
		decodeInto(t, env.Result, &cov)
		if len(cov.Items) != 1 {
			t.Fatalf("coverage: %+v", cov)
		}
		it := cov.Items[0]
		if it.ObservedSlots != wantObserved || it.DenominatorOk != wantComplete || len(it.Gaps) != 0 {
			t.Fatalf("coverage: %+v", it)
		}
	}
	checkCoverage(1, false)

	planParams := map[string]any{
		"seriesIds": params["seriesIds"], "range": params["range"], "discoveryVersion": "local",
		"mode": "backfill", "reason": "explicit dashboard request",
		"budget": map[string]any{"maxRequests": float64(5), "maxBytes": float64(10000)},
	}
	env, err := r.dispatch("fetch_plan", planParams)
	if err != nil {
		t.Fatal(err)
	}
	var plan app.Plan
	decodeInto(t, env.Result, &plan)
	if len(plan.Series) != 1 || len(plan.Series[0].Fetch) != 1 || plan.EstRows != 2 {
		t.Fatalf("plan: %+v", plan)
	}
	if got := plan.Series[0].Fetch[0].Start; !got.Equal(t0.Add(time.Minute)) {
		t.Fatalf("fetch start %s includes an already stored minute", got)
	}
	if _, err := r.store.PublishBarsPage("j2", series, "snap_rest", "cur", barsRange(series, 1, 2, nil), []byte(`{"page":2}`)); err != nil {
		t.Fatal(err)
	}
	checkCoverage(3, true)
	if _, known := r.store.ListingStart(series); known {
		t.Fatal("proof of window coverage must not be stored as a listing date")
	}
}
