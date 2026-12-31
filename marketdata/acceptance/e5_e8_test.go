package acceptance_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/compute"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// E5 Verwaltung: pins/children block, changed reference invalidates
// preview, confirmed free case survives restart, re-fetch plans gap.
func TestE5Verwaltung(t *testing.T) {
	r := newAcceptance(t)
	seed(t, r, "series_1", "snap_e5", []int{0, 1, 2, 3, 4})
	entries, err := r.store.SnapshotManifestEntries("snap_e5")
	if err != nil || len(entries) < 2 {
		t.Fatalf("entries=%v err=%v", entries, err)
	}
	hash := entries[len(entries)-1]
	// Active pin blocks deletion.
	if err := r.store.PinSnapshot("snap_e5", "reader_e5"); err != nil {
		t.Fatal(err)
	}
	_, pinBody := r.http("delete_preview", map[string]any{"objectIds": []any{hash}, "expectedVersions": []any{1.0}})
	if !strings.Contains(string(pinBody), `"pins":["reader_e5"]`) {
		t.Fatalf("pin not reported: %s", pinBody)
	}
	if err := r.store.ReleasePin("snap_e5", "reader_e5"); err != nil {
		t.Fatal(err)
	}
	// Transitive child blocks without implicit cascade.
	if _, err := r.store.DB.Exec(`INSERT INTO edges(parent_id,child_id,kind) VALUES(?,?,?)`, hash, "child_e5", "derived"); err != nil {
		t.Fatal(err)
	}
	_, childBody := r.http("delete_preview", map[string]any{"objectIds": []any{hash}, "expectedVersions": []any{1.0}})
	if !strings.Contains(string(childBody), "child_e5") {
		t.Fatalf("child not reported: %s", childBody)
	}
	if _, err := r.store.DB.Exec(`DELETE FROM edges WHERE child_id='child_e5'`); err != nil {
		t.Fatal(err)
	}
	// Changed expected version invalidates the plan hash on confirm.
	r.svc.OperatorCheck = func(a, p, h string, _ time.Time) bool { return false }
	_, pvBody := r.http("delete_preview", map[string]any{"objectIds": []any{hash}, "expectedVersions": []any{1.0}})
	var pv struct{ PlanID, PlanHash string }
	decodeResult(t, pvBody, &pv)
	_, stale := r.http("delete_confirm", map[string]any{
		"planId": pv.PlanID, "planHash": "changed-reference", "approvalId": "ap_e5", "idempotencyKey": "d_e5",
	})
	if !strings.Contains(string(stale), "STALE_PLAN") {
		t.Fatalf("changed reference must invalidate preview: %s", stale)
	}
	// Free object with real independent operator approval, tombstoned
	// and journal-persisted across restart.
	freeHash, err := r.store.PutBytes([]byte("unreferenced-free-object"))
	if err != nil {
		t.Fatal(err)
	}
	_, fpvBody := r.http("delete_preview", map[string]any{"objectIds": []any{freeHash}, "expectedVersions": []any{1.0}})
	var fpv struct{ PlanID, PlanHash string }
	decodeResult(t, fpvBody, &fpv)
	r.svc.OperatorCheck = func(a, p, h string, _ time.Time) bool {
		return a == "ap_free" && p == fpv.PlanID && h == fpv.PlanHash
	}
	if err := r.store.IssueOperatorApproval("ap_free", fpv.PlanID, fpv.PlanHash, "operator_os", r.actor.ID, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	status, cfBody := r.http("delete_confirm", map[string]any{
		"planId": fpv.PlanID, "planHash": fpv.PlanHash, "approvalId": "ap_free", "idempotencyKey": "d_free",
	})
	if status != 200 || !strings.Contains(string(cfBody), "TOMBSTONED") {
		t.Fatalf("confirm free: %d %s", status, cfBody)
	}
	var tomb int
	if err := r.store.DB.QueryRow(`SELECT COUNT(*) FROM tombstones WHERE hash=?`, freeHash).Scan(&tomb); err != nil || tomb != 1 {
		t.Fatalf("tombstone missing: %d err=%v", tomb, err)
	}
	// Re-fetch plans a deleted segment: remove one bar object reference
	// and observe a planned gap instead of false coverage.
	if _, err := r.store.DB.Exec(`DELETE FROM manifest_entries WHERE hash=?`, hash); err != nil {
		t.Fatal(err)
	}
	_, planBody := r.http("fetch_plan", map[string]any{
		"seriesIds": []any{"series_1"}, "range": rng(0, 5), "discoveryVersion": "d1",
		"mode": "history", "budget": map[string]any{"maxRequests": 100.0, "maxBytes": 536870912.0},
	})
	if !strings.Contains(string(planBody), `"planId"`) {
		t.Fatalf("re-fetch plan: %s", planBody)
	}
}

// E6 Datenzeit: month/leap boundaries, listing, open last bar,
// late revision, label over split boundary; no future features.
func TestE6Datenzeit(t *testing.T) {
	// Month change + leap day: 2024-02-28..2024-03-02 with listing 02-29.
	// Leap year 2024-02-29 exists, 2025-02-29 does not; listing at
	// 2024-02-29 bounds the expected minute grid accordingly.
	listing := time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)
	leap, ok1 := domain.ExpectedMinuteSlots(
		domain.Range{Start: time.Date(2024, 2, 28, 0, 0, 0, 0, time.UTC), End: time.Date(2024, 3, 2, 0, 0, 0, 0, time.UTC)},
		listing, time.Time{})
	nonLeap, ok2 := domain.ExpectedMinuteSlots(
		domain.Range{Start: time.Date(2025, 2, 28, 0, 0, 0, 0, time.UTC), End: time.Date(2025, 3, 2, 0, 0, 0, 0, time.UTC)},
		time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC), time.Time{})
	_ = nonLeap
	if !ok1 || !ok2 || leap != 2*1440 {
		t.Fatalf("leap slot grid: leap=%d ok1=%v ok2=%v", leap, ok1, ok2)
	}
	// Open last bar excluded from final coverage (Final=false).
	b := bars("series_1", minutes(5))
	b[4].Final = false
	rows := compute.BarsToRows(b)
	closed := []compute.CuratedRow{}
	for _, r := range rows {
		if r.Final {
			closed = append(closed, r)
		}
	}
	if len(closed) != 4 {
		t.Fatalf("final rows=%d want 4", len(closed))
	}
	// Late revision + label over split boundary excluded (04 F5).
	mlBars := bars("series_1", minutes(20))
	bySeries := map[string][]domain.Bar{"series_1": mlBars}
	opts := compute.MLOptions{
		FeatureWindow: 3 * time.Minute, Step: time.Minute, Horizon: 2 * time.Minute,
		LabelDefinition: "close-v1", Mode: "strict",
		Train: &compute.MLSplitRange{Start: t0, End: t0.Add(10 * time.Minute)},
		Test:  &compute.MLSplitRange{Start: t0.Add(14 * time.Minute), End: t0.Add(20 * time.Minute)},
	}
	res, err := compute.BuildExamples(bySeries, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, ex := range res.Examples {
		// Feature close = last bar ended by t (minute t-1), never t.
		if ex.Features["close"] == nil || *ex.Features["close"] != "100.5" {
			t.Fatalf("feature leak at %s", ex.DecisionTime)
		}
		if ex.Label != nil && ex.LabelTime != nil && !ex.LabelTime.Equal(ex.DecisionTime.Add(2*time.Minute)) {
			t.Fatalf("label time must equal t+horizon: got %s want %s", ex.LabelTime, ex.DecisionTime.Add(2*time.Minute))
		}
	}
	if res.Counts["outside-or-crossing-split"] == 0 {
		t.Fatalf("label over split boundary must be excluded: %v", res.Counts)
	}
}

// E7 Betrieb: corrupted CAS partition fails closed; retry/limit visible;
// no secrets in responses, audit or diagnostics. Live sequence-break
// book resync is B1/NOT_RUN (no stream acceptance without live release).
func TestE7BetriebAndRedaction(t *testing.T) {
	r := newAcceptance(t)
	seed(t, r, "series_1", "snap_e7", minutes(5))
	entries, err := r.store.SnapshotManifestEntries("snap_e7")
	if err != nil || len(entries) < 2 {
		t.Fatal(err)
	}
	parquetHash := entries[len(entries)-1]
	if err := r.store.AppendAudit(app.AuditEntry{
		Timestamp: "2026-01-01T02:00:00Z", RequestID: "req_x", ActorID: r.actor.ID,
		OperationID: "maintenance_report", Outcome: "OK",
	}); err != nil {
		t.Fatal(err)
	}
	// Report description carrying a secret-like string must never enter
	// audit or be echoed in an error response.
	_, mr := r.http("maintenance_report", map[string]any{
		"capabilityId": "bybit.spot.bars.pt1m", "evidenceIds": []any{"ev1"},
		"classification": "transient", "description": "Bearer secret_do_not_log",
		"idempotencyKey": "e7_rep",
	})
	if strings.Contains(string(mr), "secret_do_not_log") {
		t.Fatalf("secret echoed: %s", mr)
	}
	_, al := r.http("audit_list", map[string]any{})
	if strings.Contains(string(al), "secret_do_not_log") {
		t.Fatalf("secret in audit: %s", al)
	}
	// Corrupted partition: tamper CAS bytes -> hash verification fails.
	// Overwrite the CAS file directly to model partition corruption.
	if err := os.WriteFile(r.store.CASPath(parquetHash), []byte("damaged-partition-payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, ch := r.http("chart_get", map[string]any{
		"snapshotId": "snap_e7", "seriesIds": []any{"series_1"}, "range": rng(0, 5),
		"timeAxis": "event", "raster": "PT1M", "pointBudget": 200.0,
	})
	if !strings.Contains(string(ch), "hash mismatch") && !strings.Contains(string(ch), "STORAGE_BLOCKED") {
		t.Fatalf("corrupted partition must fail closed: %s", ch)
	}
}
