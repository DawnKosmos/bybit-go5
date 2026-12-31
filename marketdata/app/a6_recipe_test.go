package app_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/storage"
)

func mlBars() []domain.Bar {
	return barsRange("series_1", 0, 20, func(i int, b *domain.Bar) {
		c := fmt.Sprint(100 + i)
		b.Close = c
		b.Open, b.High, b.Low = c, c, c
	})
}

func mlRecipe(mode string, extra map[string]any) map[string]any {
	at := func(min int) string { return domain.FormatUTC(t0.Add(time.Duration(min) * time.Minute)) }
	ml := map[string]any{
		"featureWindow": "PT3M", "step": "PT1M", "horizon": "PT2M",
		"labelDefinition": "close-v1", "mode": mode,
	}
	for k, v := range extra {
		ml[k] = v
	}
	steps := []any{map[string]any{"type": "split", "horizonMs": 120000.0,
		"train":      map[string]any{"start": at(0), "end": at(12)},
		"validation": map[string]any{"start": at(14), "end": at(20)}}}
	return curateParams(steps, 20, map[string]any{"ml": ml})
}

func TestCurateMLNoFutureAndParquet(t *testing.T) {
	r := a6Rig(t, mlBars())
	env, aerr := r.dispatch("curate_preview", mlRecipe("strict", nil))
	if aerr != nil {
		t.Fatalf("preview: %+v", aerr)
	}
	var pv struct {
		PlanID      string         `json:"planId"`
		PlanHash    string         `json:"planHash"`
		Fingerprint string         `json:"fingerprint"`
		MLCounts    map[string]int `json:"mlCounts"`
	}
	decodeInto(t, env.Result, &pv)
	if pv.MLCounts["accepted"] == 0 {
		t.Fatalf("no accepted examples: %v", pv.MLCounts)
	}
	if pv.MLCounts["outside-or-crossing-split"] == 0 {
		t.Fatalf("crossing examples must be excluded: %v", pv.MLCounts)
	}
	envStart, aerr := r.dispatch("curate_start", map[string]any{
		"planId": pv.PlanID, "planHash": pv.PlanHash, "idempotencyKey": "ml1",
	})
	if aerr != nil {
		t.Fatalf("start: %+v", aerr)
	}
	job := envStart.Result.(app.Job)
	if job.State != app.JobSucceeded {
		t.Fatalf("job=%s payload=%v", job.State, job.Payload)
	}
	hash, _ := job.Payload["artifactHash"].(string)
	data, err := r.store.GetBytes(hash)
	if err != nil {
		t.Fatal(err)
	}
	examples, err := storage.ReadMLParquet(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(examples) != pv.MLCounts["accepted"] {
		t.Fatalf("parquet examples=%d accepted=%d", len(examples), pv.MLCounts["accepted"])
	}
	for _, ex := range examples {
		// No future values (04 F5): feature close is the LAST bar ended
		// by t (minute t-1), never the bar at t itself.
		mins := int(ex.DecisionTime.Sub(t0) / time.Minute)
		wantFeat := fmt.Sprint(100 + mins - 1)
		if ex.Features["close"] == nil || *ex.Features["close"] != wantFeat {
			t.Fatalf("t=%v feature close=%v want %s (future leak)", ex.DecisionTime, ex.Features["close"], wantFeat)
		}
		if ex.Label == nil || *ex.Label != fmt.Sprint(100+mins+2) {
			t.Fatalf("t=%v label=%v want %d", ex.DecisionTime, ex.Label, 100+mins+2)
		}
	}
	// Simulated mode is a different dataset identity (04).
	envSim, aerr := r.dispatch("curate_preview", mlRecipe("simulated", nil))
	if aerr != nil {
		t.Fatalf("sim preview: %+v", aerr)
	}
	var pvSim struct {
		Fingerprint string `json:"fingerprint"`
	}
	decodeInto(t, envSim.Result, &pvSim)
	if pvSim.Fingerprint == pv.Fingerprint {
		t.Fatal("strict/simulated fingerprints must differ")
	}
	// Label observability bound excludes not-yet-observable labels.
	envObs, aerr := r.dispatch("curate_preview", mlRecipe("strict", map[string]any{
		"labelAsOf": domain.FormatUTC(t0.Add(4 * time.Minute)),
	}))
	if aerr != nil {
		t.Fatalf("obs preview: %+v", aerr)
	}
	var pvObs struct {
		MLCounts map[string]int `json:"mlCounts"`
	}
	decodeInto(t, envObs.Result, &pvObs)
	if pvObs.MLCounts["label-not-yet-observable"] == 0 {
		t.Fatalf("labelAsOf must exclude: %v", pvObs.MLCounts)
	}
	// Split gap shorter than horizon is invalid (04 embargo rule).
	at := func(min int) string { return domain.FormatUTC(t0.Add(time.Duration(min) * time.Minute)) }
	params := mlRecipe("strict", map[string]any{"splits": map[string]any{
		"train":      map[string]any{"start": at(0), "end": at(12)},
		"validation": map[string]any{"start": at(13), "end": at(20)},
	}})
	if _, aerr := r.dispatch("curate_preview", params); aerr == nil || aerr.Code != domain.ErrInvalidInput {
		t.Fatalf("short embargo gap must fail: %+v", aerr)
	}
}

func TestRecipeLifecycleAndAnalysisExport(t *testing.T) {
	bars := barsRange("series_1", 0, 5, func(i int, b *domain.Bar) {
		c := fmt.Sprint(10 * (i + 1))
		b.Close = c
		b.Open, b.High, b.Low = c, c, c
	})
	r := a6Rig(t, bars)
	env, aerr := r.dispatch("recipe_preview", map[string]any{
		"snapshotIds": []any{"snap_a6"}, "analysisOperation": "quality",
		"parameters": map[string]any{
			"seriesIds": []any{"series_1"}, "range": rangeParams(0, 5),
			"timeAxis": "event", "metricIds": []any{"slot-coverage", "price-max"},
		},
	})
	if aerr != nil {
		t.Fatalf("recipe_preview: %+v", aerr)
	}
	var pv struct {
		PlanID     string `json:"planId"`
		PlanHash   string `json:"planHash"`
		RecipeHash string `json:"recipeHash"`
	}
	decodeInto(t, env.Result, &pv)
	if pv.RecipeHash == "" {
		t.Fatal("recipe hash missing")
	}
	save := func(expected float64, idem string) (app.Envelope, *domain.AppError) {
		return r.dispatch("recipe_save", map[string]any{
			"planId": pv.PlanID, "planHash": pv.PlanHash,
			"expectedVersion": expected, "idempotencyKey": idem,
		})
	}
	env1, aerr := save(1, "sv1")
	if aerr != nil {
		t.Fatalf("save v1: %+v", aerr)
	}
	var sv struct {
		RecipeID string `json:"recipeId"`
		Version  int64  `json:"version"`
	}
	decodeInto(t, env1.Result, &sv)
	if sv.Version != 1 {
		t.Fatalf("version=%d", sv.Version)
	}
	if _, aerr := save(1, "sv1b"); aerr == nil || aerr.Code != domain.ErrInvalidInput {
		t.Fatalf("stale expectedVersion must fail: %+v", aerr)
	}
	if _, aerr := save(2, "sv2"); aerr != nil {
		t.Fatalf("save v2: %+v", aerr)
	}
	envRun, aerr := r.dispatch("recipe_run", map[string]any{
		"recipeId": sv.RecipeID, "version": 1.0, "budget": map[string]any{}, "idempotencyKey": "run1",
	})
	if aerr != nil {
		t.Fatalf("run: %+v", aerr)
	}
	job := envRun.Result.(app.Job)
	if job.State != app.JobSucceeded {
		t.Fatalf("run job=%s", job.State)
	}
	artifactHash, _ := job.Payload["artifactHash"].(string)
	if artifactHash == "" {
		t.Fatalf("no artifact hash: %v", job.Payload)
	}
	// Bounded result paging with bound cursor.
	envPage, aerr := r.dispatch("recipe_result_get", map[string]any{"artifactId": artifactHash, "limit": 1.0})
	if aerr != nil {
		t.Fatalf("result_get: %+v", aerr)
	}
	var page struct {
		Items []map[string]any `json:"items"`
		Total int              `json:"totalEligible"`
		Next  string           `json:"nextCursor"`
		Hash  string           `json:"resultHash"`
	}
	decodeInto(t, envPage.Result, &page)
	if len(page.Items) != 1 || page.Total != 2 || page.Next == "" || page.Hash == "" {
		t.Fatalf("page=%+v", page)
	}
	// Foreign actor with the same cursor is refused.
	other := r.actor
	other.ID = "actor_other"
	_, aerr = r.svc.Dispatch(app.Request{OperationID: "recipe_result_get", Actor: other, Params: map[string]any{
		"artifactId": artifactHash, "limit": 1.0, "cursor": page.Next,
	}})
	if aerr == nil || aerr.Code != domain.ErrForbidden {
		t.Fatalf("foreign cursor: %+v", aerr)
	}
	// Analysis export (CSV) over the result artifact.
	envExp, aerr := r.dispatch("export_preview", map[string]any{
		"profile": "analysis-csv", "resultArtifactId": artifactHash, "recipe": map[string]any{},
		"range": rangeParams(0, 5), "fieldIds": []any{"close"},
	})
	if aerr != nil {
		t.Fatalf("analysis preview: %+v", aerr)
	}
	var epv struct {
		PlanID   string `json:"planId"`
		PlanHash string `json:"planHash"`
		Rows     int    `json:"rows"`
	}
	decodeInto(t, envExp.Result, &epv)
	if epv.Rows != 2 {
		t.Fatalf("analysis rows=%d", epv.Rows)
	}
	envExpStart, aerr := r.dispatch("export_start", map[string]any{
		"planId": epv.PlanID, "planHash": epv.PlanHash, "idempotencyKey": "expA",
	})
	if aerr != nil {
		t.Fatalf("analysis start: %+v", aerr)
	}
	ejob := envExpStart.Result.(app.Job)
	ehash, _ := ejob.Payload["artifactHash"].(string)
	csvData, err := r.store.GetBytes(ehash)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(csvData), "seriesId,windowStart,windowEnd,metricId,metricVersion,value,unit,validCount,excludedCount,reason\n") {
		t.Fatalf("csv header: %.80q", csvData)
	}
	if !strings.Contains(string(csvData), "price-max") {
		t.Fatalf("csv must contain price-max row: %s", csvData)
	}
}
