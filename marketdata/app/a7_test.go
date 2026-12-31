package app_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func marshalRaw(v any) ([]byte, error) { return json.Marshal(v) }

func a7Rig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	r.svc.Snapshot = r.store
	r.svc.Artifacts = r.store
	r.svc.ExportPlans = r.store
	r.svc.CuratePlans = r.store
	r.svc.Recipes = r.store
	r.svc.Audit = r.store
	r.svc.DeletePlans = r.store
	r.svc.Maintenance = r.store
	r.svc.Catalog = r.store
	r.svc.ParquetWriter = nil
	for _, right := range []string{"sample", "export", "curate", "compute", "diagnose", "report", "delete"} {
		r.actor.Rights[right] = true
	}
	if _, err := r.store.PublishBarsPage("seedjob", "series_1", "snap_a7", "cur",
		barsRange("series_1", 0, 5, nil), []byte(`{"retCode":0}`)); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCoverageAndMaintenanceAndAudit(t *testing.T) {
	r := a7Rig(t)
	env, aerr := r.dispatch("coverage_get", map[string]any{
		"seriesIds": []any{"series_1"}, "range": rangeParams(0, 5), "discoveryVersion": "d1",
	})
	if aerr != nil {
		t.Fatalf("coverage: %+v", aerr)
	}
	var cov struct {
		Items []struct {
			SeriesID string   `json:"seriesId"`
			Evidence []string `json:"evidenceIds"`
			Remote   string   `json:"remoteStatus"`
			Local    bool     `json:"local"`
		} `json:"items"`
	}
	decodeInto(t, env.Result, &cov)
	if len(cov.Items) != 1 || len(cov.Items[0].Evidence) != 5 || cov.Items[0].Remote != "NOT_RUN" || !cov.Items[0].Local {
		t.Fatalf("coverage=%+v", cov)
	}
	envMR, aerr := r.dispatch("maintenance_report", map[string]any{
		"capabilityId": "bybit.spot.bars.pt1m", "evidenceIds": []any{"ev1"},
		"classification": "transient", "description": "429 observed", "idempotencyKey": "m1",
	})
	if aerr != nil {
		t.Fatalf("report: %+v", aerr)
	}
	envMG, aerr := r.dispatch("maintenance_get", map[string]any{"capabilityId": "bybit.spot.bars.pt1m"})
	if aerr != nil {
		t.Fatalf("maintenance_get: %+v", aerr)
	}
	var mg struct {
		Reports []map[string]any `json:"reports"`
	}
	decodeInto(t, envMG.Result, &mg)
	if len(mg.Reports) != 1 || mg.Reports[0]["classification"] != "transient" {
		t.Fatalf("reports=%+v", mg.Reports)
	}
	// Audit is append-only and redacted: no params/secrets.
	envA, aerr := r.dispatch("audit_list", map[string]any{})
	if aerr != nil {
		t.Fatalf("audit_list: %+v", aerr)
	}
	var aud struct {
		Items []map[string]any `json:"items"`
	}
	decodeInto(t, envA.Result, &aud)
	// audit_list records itself after building its result -> 3 prior.
	if len(aud.Items) < 3 {
		t.Fatalf("audit entries=%d", len(aud.Items))
	}
	b, _ := marshalRaw(envA.Result)
	if strings.Contains(string(b), "429 observed") {
		t.Fatal("audit must not carry descriptions/params")
	}
	// Filter by operation and actor.
	envAF, aerr := r.dispatch("audit_list", map[string]any{"operationId": "coverage_get", "actorId": r.actor.ID})
	if aerr != nil {
		t.Fatalf("audit filter: %+v", aerr)
	}
	var audF struct {
		Items []map[string]any `json:"items"`
	}
	decodeInto(t, envAF.Result, &audF)
	for _, it := range audF.Items {
		if it["operationId"] != "coverage_get" || it["outcome"] != "OK" {
			t.Fatalf("unexpected filtered audit=%+v", it)
		}
	}
	_ = envMR
}

func TestDeletePreviewBlockedAndConfirmGated(t *testing.T) {
	r := a7Rig(t)
	entries, err := r.store.SnapshotManifestEntries("snap_a7")
	if err != nil || len(entries) < 2 {
		t.Fatalf("manifest entries=%v err=%v", entries, err)
	}
	hash := entries[len(entries)-1]
	// Without operator channel, confirm must fail closed (09 R3).
	envP, aerr := r.dispatch("delete_preview", map[string]any{
		"objectIds": []any{hash}, "expectedVersions": []any{1.0},
	})
	if aerr != nil {
		t.Fatalf("preview: %+v", aerr)
	}
	var pv struct {
		PlanID                  string `json:"planId"`
		PlanHash                string `json:"planHash"`
		LogicalBytes            int64  `json:"logicalBytes"`
		OperatorChannelRequired bool   `json:"operatorChannelRequired"`
	}
	decodeInto(t, envP.Result, &pv)
	if !pv.OperatorChannelRequired || pv.LogicalBytes <= 0 {
		t.Fatalf("preview=%+v", pv)
	}
	_, aerr = r.dispatch("delete_confirm", map[string]any{
		"planId": pv.PlanID, "planHash": pv.PlanHash, "approvalId": "apr_1", "idempotencyKey": "d1",
	})
	if aerr == nil || aerr.Code != domain.ErrUnavailable {
		t.Fatalf("confirm without operator channel: %+v", aerr)
	}
	// Simulated independent operator identity + single-use approval.
	r.svc.OperatorCheck = func(approvalID, planID, planHash string, now time.Time) bool {
		return approvalID == "apr_1" && planID == pv.PlanID && planHash == pv.PlanHash
	}
	if err := r.store.IssueOperatorApproval("apr_1", pv.PlanID, pv.PlanHash, "operator_os", r.actor.ID, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	envC, aerr := r.dispatch("delete_confirm", map[string]any{
		"planId": pv.PlanID, "planHash": pv.PlanHash, "approvalId": "apr_1", "idempotencyKey": "d1",
	})
	if aerr != nil {
		t.Fatalf("confirm with approval: %+v", aerr)
	}
	var cf struct {
		JournalID string `json:"journalId"`
		State     string `json:"state"`
	}
	decodeInto(t, envC.Result, &cf)
	if cf.JournalID == "" || cf.State != "TOMBSTONED" {
		t.Fatalf("confirm=%+v", cf)
	}
	// Replay of the same approval fails atomically.
	_, aerr = r.dispatch("delete_confirm", map[string]any{
		"planId": pv.PlanID, "planHash": pv.PlanHash, "approvalId": "apr_1", "idempotencyKey": "d2",
	})
	if aerr == nil || aerr.Code != domain.ErrInvalidState {
		t.Fatalf("approval replay must fail: %+v", aerr)
	}
	// WHY B5 regression: an invented object ID must fail closed with
	// NOT_FOUND instead of producing a 0-byte "Blockiert: keine" plan.
	_, aerr = r.dispatch("delete_preview", map[string]any{
		"objectIds": []any{"artifact_missing_test"}, "expectedVersions": []any{1.0},
	})
	if aerr == nil || aerr.Code != domain.ErrNotFound {
		t.Fatalf("invented object ID must be rejected with NOT_FOUND: %+v", aerr)
	}
	// Active pin blocks deletion in preview.
	if err := r.store.PinSnapshot("snap_a7", "reader-1"); err != nil {
		t.Fatal(err)
	}
	envPin, aerr := r.dispatch("delete_preview", map[string]any{
		"objectIds": []any{hash}, "expectedVersions": []any{1.0},
	})
	if aerr != nil {
		t.Fatalf("pin preview: %+v", aerr)
	}
	var pp struct {
		Pins    []string `json:"pins"`
		Blocked []string `json:"blocked"`
	}
	decodeInto(t, envPin.Result, &pp)
	if len(pp.Pins) == 0 || len(pp.Blocked) == 0 {
		t.Fatalf("pin must block: %+v", pp)
	}
	// Children block deletion (no implicit cascade, 02).
	_, err = r.store.DB.Exec(`INSERT INTO edges(parent_id,child_id,kind) VALUES(?,?,?)`, hash, "child_x", "derived")
	if err != nil {
		t.Fatal(err)
	}
	envChild, aerr := r.dispatch("delete_preview", map[string]any{
		"objectIds": []any{hash}, "expectedVersions": []any{1.0},
	})
	if aerr != nil {
		t.Fatalf("child preview: %+v", aerr)
	}
	var pc struct {
		Children []string `json:"children"`
		Blocked  []string `json:"blocked"`
	}
	decodeInto(t, envChild.Result, &pc)
	if len(pc.Children) != 1 {
		t.Fatalf("children=%v", pc.Children)
	}
}
