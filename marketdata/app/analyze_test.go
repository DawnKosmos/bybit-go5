package app_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/storage"
)

func analyzeRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	r.svc.Snapshot = r.store
	r.svc.Artifacts = r.store
	r.svc.ExportPlans = r.store
	r.svc.ParquetWriter = storage.WriteBarsParquet
	r.svc.Catalog = r.store
	r.actor.Rights["sample"] = true
	r.actor.Rights["export"] = true
	// bars 00,01(no turnover),03,04 in snapshot snap_q
	var bars []domain.Bar
	for _, m := range []int{0, 1, 3, 4} {
		b := testBar("series_1", t0.Add(time.Duration(m)*time.Minute))
		if m == 1 {
			b.Turnover = ""
			b.Presence["turnover"] = domain.Missing
		}
		bars = append(bars, b)
	}
	raw := []byte(`{"retCode":0,"result":{"category":"spot","brandNewField":"keep","list":[["1767225600000"]]}}`)
	if _, err := r.store.PublishBarsPage("seedjob", "series_1", "snap_q", "cur", bars, raw); err != nil {
		t.Fatal(err)
	}
	return r
}

type qRow struct {
	SeriesID string  `json:"seriesId"`
	MetricID string  `json:"metricId"`
	Value    any     `json:"value"`
	Reason   *string `json:"reason"`
}

func rowsOf(t *testing.T, env app.Envelope) []qRow {
	t.Helper()
	b, _ := json.Marshal(env.Result)
	var parsed struct {
		Rows []qRow `json:"rows"`
	}
	if err := json.Unmarshal(b, &parsed); err != nil {
		t.Fatal(err)
	}
	return parsed.Rows
}

func TestQualityOracleAndFieldMissing(t *testing.T) {
	r := analyzeRig(t)
	env, aerr := r.dispatch("quality_get", map[string]any{
		"snapshotId": "snap_q", "seriesIds": []any{"series_1"}, "range": rangeParams(0, 5),
		"timeAxis": "event", "metricIds": []any{"slot-coverage", "field-missing"},
		"fieldIds": []any{"turnover"}, "groupBy": "series",
	})
	if aerr != nil {
		t.Fatalf("quality_get: %+v", aerr)
	}
	rows := rowsOf(t, env)
	if len(rows) != 2 {
		t.Fatalf("rows=%d", len(rows))
	}
	byID := map[string]qRow{}
	for _, row := range rows {
		byID[row.MetricID] = row
	}
	if byID["slot-coverage"].Value != "0.8" {
		t.Fatalf("slot-coverage=%v want 0.8", byID["slot-coverage"].Value)
	}
	if byID["field-missing"].Value != "0.25" {
		t.Fatalf("field-missing=%v want 0.25 reason=%v", byID["field-missing"].Value, byID["field-missing"].Reason)
	}
	// Unknown snapshot -> NOT_FOUND.
	_, aerr = r.dispatch("quality_get", map[string]any{
		"snapshotId": "snap_nope", "seriesIds": []any{"series_1"}, "range": rangeParams(0, 5),
		"timeAxis": "event", "metricIds": []any{"slot-coverage"},
	})
	if aerr == nil || aerr.Code != domain.ErrNotFound {
		t.Fatalf("unknown snapshot: %+v", aerr)
	}
	// Unknown metric -> INVALID_INPUT.
	_, aerr = r.dispatch("quality_get", map[string]any{
		"snapshotId": "snap_q", "seriesIds": []any{"series_1"}, "range": rangeParams(0, 5),
		"timeAxis": "event", "metricIds": []any{"made-up"},
	})
	if aerr == nil || aerr.Code != domain.ErrInvalidInput {
		t.Fatalf("unknown metric: %+v", aerr)
	}
}

func TestSampleCursorBoundAndWholeStockGuard(t *testing.T) {
	r := analyzeRig(t)
	params := func(cursor string) map[string]any {
		p := map[string]any{
			"snapshotId": "snap_q", "seriesId": "series_1", "range": rangeParams(0, 5),
			"fieldIds": []any{"close", "turnover"}, "count": 2.0,
		}
		if cursor != "" {
			p["cursor"] = cursor
		}
		return p
	}
	env, aerr := r.dispatch("sample_get", params(""))
	if aerr != nil {
		t.Fatalf("sample: %+v", aerr)
	}
	b, _ := json.Marshal(env.Result)
	var res struct {
		Rows       []map[string]any `json:"rows"`
		NextCursor string           `json:"nextCursor"`
		Total      int              `json:"totalEligible"`
	}
	if err := json.Unmarshal(b, &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 2 || res.NextCursor == "" || res.Total != 4 {
		t.Fatalf("page1=%+v", res)
	}
	env2, aerr := r.dispatch("sample_get", params(res.NextCursor))
	if aerr != nil {
		t.Fatalf("sample page2: %+v", aerr)
	}
	b2, _ := json.Marshal(env2.Result)
	var res2 struct {
		Rows []map[string]any `json:"rows"`
	}
	_ = json.Unmarshal(b2, &res2)
	if len(res2.Rows) != 2 {
		t.Fatalf("page2 rows=%d", len(res2.Rows))
	}
	// Foreign actor with the same cursor -> FORBIDDEN (bound cursor).
	other := r.actor
	other.ID = "actor_other"
	_, aerr = r.svc.Dispatch(app.Request{OperationID: "sample_get", Actor: other, Params: params(res.NextCursor)})
	if aerr == nil || aerr.Code != domain.ErrForbidden {
		t.Fatalf("foreign cursor: %+v", aerr)
	}
	// Whole-stock request (count >= total and range covers all) is reduced.
	pAll := params("")
	pAll["count"] = 20.0
	env3, aerr := r.dispatch("sample_get", pAll)
	if aerr != nil {
		t.Fatalf("sample all: %+v", aerr)
	}
	b3, _ := json.Marshal(env3.Result)
	var res3 struct {
		Rows   []map[string]any `json:"rows"`
		Reason string           `json:"reason"`
	}
	_ = json.Unmarshal(b3, &res3)
	if len(res3.Rows) != 3 {
		t.Fatalf("whole-stock guard rows=%d want 3 (total-1)", len(res3.Rows))
	}
}

func TestExportPreviewStartFingerprintAndGate(t *testing.T) {
	r := analyzeRig(t)
	preview := func(fields []any, recipe map[string]any) app.Envelope {
		env, aerr := r.dispatch("export_preview", map[string]any{
			"snapshotIds": []any{"snap_q"}, "profile": "new-csv", "range": rangeParams(0, 5),
			"fieldIds": fields, "recipe": recipe,
		})
		if aerr != nil {
			t.Fatalf("preview: %+v", aerr)
		}
		return env
	}
	env := preview([]any{"openTime", "close", "turnover"}, map[string]any{})
	b, _ := json.Marshal(env.Result)
	var pv struct {
		PlanID, PlanHash, Fingerprint, QualityDecision string
		Rows                                           int
	}
	_ = json.Unmarshal(b, &pv)
	// json keys are camelCase: re-decode properly.
	var pv2 map[string]any
	_ = json.Unmarshal(b, &pv2)
	pv.PlanID, _ = pv2["planId"].(string)
	pv.PlanHash, _ = pv2["planHash"].(string)
	pv.Fingerprint, _ = pv2["fingerprint"].(string)
	pv.QualityDecision, _ = pv2["qualityDecision"].(string)
	if pv.Fingerprint == "" || pv.QualityDecision != "pass" {
		t.Fatalf("preview=%s decision=%s", pv.Fingerprint, pv.QualityDecision)
	}
	// Reproducibility: same snapshot+fields => same fingerprint.
	envAgain := preview([]any{"openTime", "close", "turnover"}, map[string]any{})
	bb, _ := json.Marshal(envAgain.Result)
	var again map[string]any
	_ = json.Unmarshal(bb, &again)
	if again["fingerprint"] != pv.Fingerprint {
		t.Fatalf("fingerprint not reproducible: %v vs %s", again["fingerprint"], pv.Fingerprint)
	}
	// Field order change => new fingerprint.
	envOrd := preview([]any{"close", "openTime", "turnover"}, map[string]any{})
	bo, _ := json.Marshal(envOrd.Result)
	var ord map[string]any
	_ = json.Unmarshal(bo, &ord)
	if ord["fingerprint"] == pv.Fingerprint {
		t.Fatal("field order must change fingerprint")
	}
	// Start -> artifact retrievable, CSV header/order exact.
	envStart, aerr := r.dispatch("export_start", map[string]any{"planId": pv.PlanID, "planHash": pv.PlanHash, "idempotencyKey": "exp1"})
	if aerr != nil {
		t.Fatalf("export_start: %+v", aerr)
	}
	job := envStart.Result.(app.Job)
	if job.State != app.JobSucceeded {
		t.Fatalf("export job=%s", job.State)
	}
	hash, _ := job.Payload["artifactHash"].(string)
	if hash == "" {
		t.Fatalf("no artifact hash in payload %v", job.Payload)
	}
	data, err := os.ReadFile(r.store.CASPath(hash))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "openTime,close,turnover\n") {
		t.Fatalf("csv header wrong: %.60q", data)
	}
	if !strings.Contains(string(data), "2026-01-01T00:01:00Z,100.5,\n") {
		t.Fatalf("missing-turnover row must encode empty field: %q", data)
	}
	// Quality gate: minCoverage 1.0 fails at 0.8; start -> QUALITY_GATE.
	envGate := preview([]any{"openTime", "close"}, map[string]any{"qualityGate": map[string]any{"minCoverage": "1"}})
	bg, _ := json.Marshal(envGate.Result)
	var gate map[string]any
	_ = json.Unmarshal(bg, &gate)
	if gate["qualityDecision"] == "pass" {
		t.Fatalf("gate must fail at 0.8 coverage: %v", gate)
	}
	_, aerr = r.dispatch("export_start", map[string]any{"planId": gate["planId"], "planHash": gate["planHash"], "idempotencyKey": "exp2"})
	if aerr == nil || aerr.Code != domain.ErrQualityGate {
		t.Fatalf("gate start: %+v", aerr)
	}
}

func TestObservedFieldsFromRaw(t *testing.T) {
	r := analyzeRig(t)
	env, aerr := r.dispatch("fields_list", map[string]any{
		"capabilityId": "bybit.spot.bars.pt1m", "snapshotId": "snap_q",
	})
	if aerr != nil {
		t.Fatalf("fields_list: %+v", aerr)
	}
	b, _ := json.Marshal(env.Result)
	if !strings.Contains(string(b), "/result/brandNewField") {
		t.Fatalf("observed catalog must contain nested unknown field: %s", b)
	}
	if !strings.Contains(string(b), "/result/list/[*]") {
		t.Fatalf("array index segment missing: %s", b)
	}
}
