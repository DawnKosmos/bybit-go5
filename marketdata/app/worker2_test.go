package app_test

import (
	"context"
	"testing"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func TestBudgetExhaustionPauses(t *testing.T) {
	r := newRig(t)
	// Range is fixed 5min in makePlan (1 page). Use a 600-minute manual plan instead.
	params := map[string]any{
		"seriesIds": []any{"series_1"}, "range": rangeParams(0, 600), "discoveryVersion": "v1",
		"mode": "history", "budget": map[string]any{"maxRequests": 1.0, "maxBytes": 1e9},
	}
	env, aerr := r.dispatch("fetch_plan", params)
	if aerr != nil {
		t.Fatalf("plan: %+v", aerr)
	}
	plan := env.Result.(app.Plan)
	// Planner marks infeasible when forecast > budget; start must LIMIT.
	if plan.Feasible {
		t.Fatalf("plan with 3 pages vs budget 1 must be infeasible")
	}
	_, aerr = r.dispatch("fetch_start", map[string]any{"planId": plan.ID, "planHash": plan.Hash, "idempotencyKey": "b1"})
	if aerr == nil || aerr.Code != domain.ErrLimit {
		t.Fatalf("infeasible start: %+v", aerr)
	}
}

func TestReservationBlocksSecondJob(t *testing.T) {
	r := newRig(t)
	plan := r.makePlan(t, "history", map[string]any{"maxRequests": 10.0, "maxBytes": 1e9})
	plan2 := r.makePlan(t, "history", map[string]any{"maxRequests": 10.0, "maxBytes": 1e9})
	j1 := r.startJob(t, plan, "res1") // runs sync to completion, releases
	if j1.State != app.JobSucceeded {
		t.Fatalf("j1=%s", j1.State)
	}
	// Simulate a competing active job holding today's reservation.
	if err := r.store.AddReservation("series_1", t0.Format("2006-01-02"), "job_other"); err != nil {
		t.Fatal(err)
	}
	j2 := r.startJob(t, plan2, "res2")
	if j2.State != app.JobQueued {
		t.Fatalf("blocked job state=%s want queued (waiting)", j2.State)
	}
	_ = r.store.ReleaseReservations("job_other")
	if err := r.svc.Worker.RunJob(context.Background(), j2.ID); err != nil {
		t.Fatal(err)
	}
	after, _, _ := r.store.GetJob(j2.ID)
	if after.State != app.JobSucceeded {
		t.Fatalf("after release state=%s", after.State)
	}
}

func TestRevalidateRequiresReason(t *testing.T) {
	r := newRig(t)
	params := map[string]any{
		"seriesIds": []any{"series_1"}, "range": rangeParams(0, 5), "discoveryVersion": "v1",
		"mode": "revalidate", "budget": map[string]any{"maxRequests": 10.0, "maxBytes": 1e9},
	}
	_, aerr := r.dispatch("fetch_plan", params)
	if aerr == nil || aerr.Code != domain.ErrInvalidInput {
		t.Fatalf("revalidate without reason: %+v", aerr)
	}
	params["reason"] = "correction of minute 03 (oracle)"
	env, aerr := r.dispatch("fetch_plan", params)
	if aerr != nil {
		t.Fatalf("revalidate with reason: %+v", aerr)
	}
	plan := env.Result.(app.Plan)
	if len(plan.Series[0].Fetch) != 1 || !plan.Series[0].Fetch[0].Start.Equal(t0) {
		t.Fatalf("revalidate fetch=%v want whole range", plan.Series[0].Fetch)
	}
}
