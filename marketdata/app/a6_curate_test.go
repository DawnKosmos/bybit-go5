package app_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func curateParams(steps []any, rangeEnd int, extra map[string]any) map[string]any {
	recipe := map[string]any{
		"version": 1.0, "seriesIds": []any{"series_1"},
		"range": rangeParams(0, rangeEnd), "timeAxis": "event",
		"fieldIds": []any{"open", "high", "low", "close", "volume", "turnover"},
		"steps":    steps,
	}
	for k, v := range extra {
		recipe[k] = v
	}
	return map[string]any{"snapshotIds": []any{"snap_a6"}, "recipe": recipe}
}

type curateOutRow struct {
	OpenTime string            `json:"openTime"`
	Values   map[string]string `json:"values"`
	Presence map[string]int    `json:"presence"`
	Imputed  map[string]bool   `json:"imputed"`
	Split    string            `json:"split"`
}

func readCurateArtifact(t *testing.T, r *rig, hash string) []curateOutRow {
	t.Helper()
	data, err := r.store.GetBytes(hash)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rows []curateOutRow `json:"rows"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Rows
}

func TestCurateImputeProjectAndStart(t *testing.T) {
	bars := barsRange("series_1", 0, 10, func(i int, b *domain.Bar) {
		if i == 2 {
			b.Turnover = ""
			b.Presence["turnover"] = domain.Missing
		}
	})
	r := a6Rig(t, bars)
	steps := []any{
		map[string]any{"type": "pastImpute", "fieldIds": []any{"turnover"}, "maxAgeMs": 120000.0},
		map[string]any{"type": "project", "fieldIds": []any{"close", "turnover"}},
	}
	params := curateParams(steps, 10, nil)
	env, aerr := r.dispatch("curate_preview", params)
	if aerr != nil {
		t.Fatalf("preview: %+v", aerr)
	}
	var pv struct {
		PlanID   string `json:"planId"`
		PlanHash string `json:"planHash"`
		RowsOut  int    `json:"rowsOut"`
		Decision string `json:"qualityDecision"`
		Report   struct {
			Steps []struct {
				Type     string `json:"type"`
				Affected int    `json:"affected"`
			} `json:"steps"`
			ImputedRows []string `json:"imputedRows"`
		} `json:"report"`
	}
	decodeInto(t, env.Result, &pv)
	if pv.RowsOut != 10 || pv.Decision != "pass" {
		t.Fatalf("preview=%+v", pv)
	}
	if len(pv.Report.Steps) != 2 || pv.Report.Steps[0].Affected != 1 {
		t.Fatalf("impute affected=%+v", pv.Report.Steps)
	}
	if len(pv.Report.ImputedRows) != 1 || !strings.Contains(pv.Report.ImputedRows[0], "00:02") {
		t.Fatalf("imputedRows=%v", pv.Report.ImputedRows)
	}
	envStart, aerr := r.dispatch("curate_start", map[string]any{
		"planId": pv.PlanID, "planHash": pv.PlanHash, "idempotencyKey": "cur1",
	})
	if aerr != nil {
		t.Fatalf("start: %+v", aerr)
	}
	job := envStart.Result.(app.Job)
	if job.State != app.JobSucceeded {
		t.Fatalf("job=%s", job.State)
	}
	hash, _ := job.Payload["artifactHash"].(string)
	rows := readCurateArtifact(t, r, hash)
	if len(rows) != 10 {
		t.Fatalf("artifact rows=%d", len(rows))
	}
	// Minute 2: turnover imputed from minute 1 (past only), masked.
	if rows[2].Values["turnover"] != "100.5" || !rows[2].Imputed["turnover"] {
		t.Fatalf("row2=%+v", rows[2])
	}
	// Project dropped volume everywhere (presence 1 = missing).
	if rows[0].Presence["volume"] != 1 {
		t.Fatalf("project must drop volume: %+v", rows[0].Presence)
	}
	// Unknown step type fails closed at preview.
	bad := curateParams([]any{map[string]any{"type": "teleport"}}, 10, nil)
	if _, aerr := r.dispatch("curate_preview", bad); aerr == nil || aerr.Code != domain.ErrInvalidInput {
		t.Fatalf("unknown step: %+v", aerr)
	}
}

func TestCurateQualityGateBlocksStart(t *testing.T) {
	r := a6Rig(t, barsRange("series_1", 0, 10, nil))
	steps := []any{map[string]any{"type": "qualityGate", "minCoverage": "1"}}
	env, aerr := r.dispatch("curate_preview", curateParams(steps, 12, nil))
	if aerr != nil {
		t.Fatalf("preview: %+v", aerr)
	}
	var pv struct {
		PlanID   string `json:"planId"`
		PlanHash string `json:"planHash"`
		Decision string `json:"qualityDecision"`
	}
	decodeInto(t, env.Result, &pv)
	if !strings.HasPrefix(pv.Decision, "fail") {
		t.Fatalf("gate must fail at 10/12 coverage: %q", pv.Decision)
	}
	_, aerr = r.dispatch("curate_start", map[string]any{
		"planId": pv.PlanID, "planHash": pv.PlanHash, "idempotencyKey": "curG",
	})
	if aerr == nil || aerr.Code != domain.ErrQualityGate {
		t.Fatalf("gate start: %+v", aerr)
	}
}

func TestCurateSplitAndScale(t *testing.T) {
	bars := barsRange("series_1", 0, 20, func(i int, b *domain.Bar) {
		c := fmt.Sprint(100 + i)
		b.Close = c
		b.Open, b.High, b.Low = c, c, c
	})
	r := a6Rig(t, bars)
	at := func(min int) string { return domain.FormatUTC(t0.Add(time.Duration(min) * time.Minute)) }
	steps := []any{
		map[string]any{"type": "split", "horizonMs": 60000.0,
			"train":      map[string]any{"start": at(0), "end": at(10)},
			"validation": map[string]any{"start": at(15), "end": at(20)}},
		map[string]any{"type": "scale", "trainingFit": true, "fieldIds": []any{"close"}},
	}
	env, aerr := r.dispatch("curate_preview", curateParams(steps, 20, nil))
	if aerr != nil {
		t.Fatalf("preview: %+v", aerr)
	}
	var pv struct {
		PlanID   string `json:"planId"`
		PlanHash string `json:"planHash"`
		Report   struct {
			SplitCounts map[string]int `json:"splitCounts"`
			Exclusions  map[string]int `json:"exclusions"`
			ScaleParams map[string]struct {
				Mean string `json:"mean"`
				Std  string `json:"std"`
			} `json:"scaleParams"`
		} `json:"report"`
	}
	decodeInto(t, env.Result, &pv)
	if pv.Report.SplitCounts["train"] != 10 || pv.Report.SplitCounts["validation"] != 5 {
		t.Fatalf("splitCounts=%v", pv.Report.SplitCounts)
	}
	if pv.Report.Exclusions["outside-splits"] != 5 {
		t.Fatalf("exclusions=%v", pv.Report.Exclusions)
	}
	// Train closes 100..109 -> mean exactly 104.5 (fit on train only).
	if pv.Report.ScaleParams["close"].Mean != "104.5" {
		t.Fatalf("scaleParams=%+v", pv.Report.ScaleParams)
	}
	envStart, aerr := r.dispatch("curate_start", map[string]any{
		"planId": pv.PlanID, "planHash": pv.PlanHash, "idempotencyKey": "curS",
	})
	if aerr != nil {
		t.Fatalf("start: %+v", aerr)
	}
	job := envStart.Result.(app.Job)
	hash, _ := job.Payload["artifactHash"].(string)
	rows := readCurateArtifact(t, r, hash)
	for _, row := range rows {
		if row.Split == "validation" && row.Values["close"] == "115" {
			t.Fatalf("validation rows must use frozen train scaling, got raw close at %s", row.OpenTime)
		}
	}
	_ = os.Stdout
}
