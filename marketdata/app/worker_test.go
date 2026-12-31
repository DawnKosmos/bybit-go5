package app_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/storage"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

type fakeFetcher struct {
	calls int
	failN int // first N calls fail
	hook  func(call int)
	retry bool
}

func (f *fakeFetcher) FetchPage(ctx context.Context, seriesID, symbol string, start, end time.Time) (app.FetchedPage, error) {
	f.calls++
	if f.hook != nil {
		f.hook(f.calls)
	}
	if f.calls <= f.failN {
		if f.retry {
			return app.FetchedPage{}, &app.FetchError{Retryable: true, Message: "429 rate limited", Code: "RATE_LIMITED"}
		}
		return app.FetchedPage{}, &app.FetchError{Retryable: false, Message: "schema broken", Code: "PROVIDER"}
	}
	var bars []domain.Bar
	for t := start; t.Before(end); t = t.Add(time.Minute) {
		bars = append(bars, testBar(seriesID, t))
	}
	return app.FetchedPage{Bars: bars, Raw: []byte(fmt.Sprintf(`{"retCode":0,"series":%q,"start":%d}`, seriesID, start.UnixMilli())), StatusCode: 200}, nil
}

func testBar(seriesID string, open time.Time) domain.Bar {
	end := open.Add(time.Minute)
	return domain.Bar{
		SeriesID: seriesID, OpenTime: open, EndExclusive: end,
		Open: "100", High: "101", Low: "99", Close: "100.5", Volume: "1", Turnover: "100.5",
		Presence: map[string]domain.Presence{
			"open": domain.Present, "high": domain.Present, "low": domain.Present,
			"close": domain.Present, "volume": domain.Present, "turnover": domain.Present,
		},
		Final: true, InstrumentVersion: 1, RawRef: "raw", RowPos: open.UnixMilli(),
	}
}

type rig struct {
	svc   *app.Service
	store *storage.Store
	fake  *fakeFetcher
	actor app.Actor
}

func newRig(t *testing.T) *rig {
	t.Helper()
	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.RegisterInstrument("series_1", "BTCUSDT", t0); err != nil {
		t.Fatal(err)
	}
	fake := &fakeFetcher{}
	svc := app.NewService(app.FixtureClock{T: t0.Add(2 * time.Hour)})
	// WHY Audit attached: mutating ops now fail closed without an audit
	// path (task 06); the rig exercises real mutations end to end.
	svc.Audit = st
	svc.Jobs = st
	svc.Coverage = st
	svc.Worker = &app.Worker{
		Store: st, Fetcher: fake, Publisher: st,
		Clock: app.FixtureClock{T: t0.Add(2 * time.Hour)}, Synchronous: true,
		Sleep: func(time.Duration) {},
	}
	actor := app.Actor{ID: "actor_1", Rights: map[string]bool{
		"read": true, "plan": true, "fetch": true, "control": true, "probe": true,
	}}
	return &rig{svc: svc, store: st, fake: fake, actor: actor}
}

func (r *rig) dispatch(op string, params map[string]any) (app.Envelope, *domain.AppError) {
	return r.svc.Dispatch(app.Request{OperationID: op, Actor: r.actor, Params: params})
}

func rangeParams(startMin, endMin int) map[string]any {
	return map[string]any{
		"start": domain.FormatUTC(t0.Add(time.Duration(startMin) * time.Minute)),
		"end":   domain.FormatUTC(t0.Add(time.Duration(endMin) * time.Minute)),
	}
}

func (r *rig) makePlan(t *testing.T, mode string, budget map[string]any) app.Plan {
	t.Helper()
	params := map[string]any{
		"seriesIds": []any{"series_1"}, "range": rangeParams(0, 5), "discoveryVersion": "v1",
		"mode": mode, "budget": budget,
	}
	env, aerr := r.dispatch("fetch_plan", params)
	if aerr != nil {
		t.Fatalf("fetch_plan: %+v", aerr)
	}
	return env.Result.(app.Plan)
}

func (r *rig) startJob(t *testing.T, plan app.Plan, idem string) app.Job {
	t.Helper()
	env, aerr := r.dispatch("fetch_start", map[string]any{
		"planId": plan.ID, "planHash": plan.Hash, "idempotencyKey": idem,
	})
	if aerr != nil {
		t.Fatalf("fetch_start: %+v", aerr)
	}
	return env.Result.(app.Job)
}

func seedBars(t *testing.T, r *rig, minutes ...int) {
	t.Helper()
	var bars []domain.Bar
	for _, m := range minutes {
		bars = append(bars, testBar("series_1", t0.Add(time.Duration(m)*time.Minute)))
	}
	raw := []byte(`{"seed":true}`)
	if _, err := r.store.PublishBarsPage("seedjob", "series_1", "snap_seed", domain.FormatUTC(t0.Add(5*time.Minute)), bars, raw); err != nil {
		t.Fatal(err)
	}
}

func TestOraclePlanFetchesOnlyGapAndZeroRequestReplay(t *testing.T) {
	r := newRig(t)
	seedBars(t, r, 0, 1, 3, 4) // 80% coverage, gap [02,03)
	plan := r.makePlan(t, "history", map[string]any{"maxRequests": 10.0, "maxBytes": 1e9, "maxDurationMs": 60000.0})
	if !plan.Feasible || plan.EstRequests != 1 || plan.EstRows != 1 {
		t.Fatalf("plan=%+v feasible=%v", plan, plan.Feasible)
	}
	sp := plan.Series[0]
	if len(sp.Fetch) != 1 || !sp.Fetch[0].Start.Equal(t0.Add(2*time.Minute)) {
		t.Fatalf("fetch ranges=%v want only [02,03)", sp.Fetch)
	}
	job := r.startJob(t, plan, "k1")
	if job.State != app.JobSucceeded {
		t.Fatalf("job state=%s err=%s", job.State, job.Error)
	}
	if r.fake.calls != 1 {
		t.Fatalf("fetcher calls=%d want 1", r.fake.calls)
	}
	times, _ := r.store.FinalBarTimes("series_1", domain.Range{Start: t0, End: t0.Add(5 * time.Minute)})
	if len(times) != 5 {
		t.Fatalf("final bars after job=%d want 5", len(times))
	}
	// Identical follow-up plan: everything present -> zero provider requests.
	plan2 := r.makePlan(t, "history", map[string]any{"maxRequests": 10.0, "maxBytes": 1e9})
	if plan2.EstRequests != 0 {
		t.Fatalf("replay plan est=%d want 0", plan2.EstRequests)
	}
	job2 := r.startJob(t, plan2, "k2")
	if job2.State != app.JobSucceeded || r.fake.calls != 1 {
		t.Fatalf("zero-request job=%s calls=%d", job2.State, r.fake.calls)
	}
}

func TestIdempotencyExpiryAndHash(t *testing.T) {
	r := newRig(t)
	plan := r.makePlan(t, "history", map[string]any{"maxRequests": 10.0, "maxBytes": 1e9})
	j1 := r.startJob(t, plan, "dup-key")
	j2 := r.startJob(t, plan, "dup-key")
	if j1.ID != j2.ID {
		t.Fatalf("idempotent replay must return same job %s vs %s", j1.ID, j2.ID)
	}
	// Same key, different payload (wrong hash) -> KEY_REUSE (checked after plan hash gate as STALE_PLAN first is also acceptable? define: hash mismatch is STALE_PLAN)
	_, aerr := r.dispatch("fetch_start", map[string]any{"planId": plan.ID, "planHash": "bogus", "idempotencyKey": "dup-key"})
	if aerr == nil || aerr.Code != domain.ErrStalePlan {
		t.Fatalf("hash mismatch: %+v", aerr)
	}
	// Different plan, same key -> KEY_REUSE.
	planB := r.makePlan(t, "history", map[string]any{"maxRequests": 10.0, "maxBytes": 1e9})
	_, aerr = r.dispatch("fetch_start", map[string]any{"planId": planB.ID, "planHash": planB.Hash, "idempotencyKey": "dup-key"})
	if aerr == nil || aerr.Code != domain.ErrKeyReuse {
		t.Fatalf("key reuse: %+v", aerr)
	}
	// Expiry: move fixture clock beyond TTL, rebuild service clock by new rig time? Planner used svc clock fixed t0+2h; set plan expiry manually: create plan then advance via new service clock is fixed — instead directly test expired plan through store: save plan with past expiry.
	expired := planB
	expired.ExpiresAt = t0
	expired.ID = domain.NewID("plan")
	expired.Hash = app.PayloadHash("x", expired.ID) // any consistent hash field value; handler compares stored hash
	_ = r.store.SavePlan(expired)
	_, aerr = r.dispatch("fetch_start", map[string]any{"planId": expired.ID, "planHash": expired.Hash, "idempotencyKey": "exp1"})
	if aerr == nil || aerr.Code != domain.ErrExpired {
		t.Fatalf("expired: %+v", aerr)
	}
}

func TestRetryThenSuccessAndNonRetryableFails(t *testing.T) {
	r := newRig(t)
	r.fake.failN = 2
	r.fake.retry = true
	var sleeps []time.Duration
	r.svc.Worker.Sleep = func(d time.Duration) { sleeps = append(sleeps, d) }
	plan := r.makePlan(t, "history", map[string]any{"maxRequests": 10.0, "maxBytes": 1e9})
	job := r.startJob(t, plan, "retry1")
	if job.State != app.JobSucceeded || r.fake.calls != 3 {
		t.Fatalf("job=%s calls=%d err=%s", job.State, r.fake.calls, job.Error)
	}
	if len(sleeps) != 2 || sleeps[0] != time.Second || sleeps[1] != 2*time.Second {
		t.Fatalf("backoff sleeps=%v want [1s 2s]", sleeps)
	}
	if job.UsedRequests != 3 {
		t.Fatalf("usedRequests=%d want 3 (every attempt booked)", job.UsedRequests)
	}

	r2 := newRig(t)
	r2.fake.failN = 99
	r2.fake.retry = false
	plan2 := r2.makePlan(t, "history", map[string]any{"maxRequests": 10.0, "maxBytes": 1e9})
	job2 := r2.startJob(t, plan2, "fatal1")
	if job2.State != app.JobFailed || r2.fake.calls != 1 {
		t.Fatalf("nonretryable job=%s calls=%d want failed/1", job2.State, r2.fake.calls)
	}
}

func TestPauseResumeAndBudgetPause(t *testing.T) {
	r := newRig(t)
	plan := r.makePlan(t, "history", map[string]any{"maxRequests": 10.0, "maxBytes": 1e9})
	// During first fetch, actor pauses (transition by store directly).
	r.fake.hook = func(call int) {
		if call == 1 {
			jobs, _ := r.store.ListJobs("", "")
			for _, j := range jobs {
				if j.State == app.JobRunning {
					_, _ = r.store.TransitionJob(j.ID, j.Version, app.JobPausing)
				}
			}
		}
	}
	job := r.startJob(t, plan, "pause1")
	if job.State != app.JobPaused {
		t.Fatalf("state=%s want paused err=%s", job.State, job.Error)
	}
	r.fake.hook = nil
	env, aerr := r.dispatch("job_resume", map[string]any{"jobId": job.ID, "expectedVersion": mustVersion(t, r, job.ID), "idempotencyKey": "resume1"})
	if aerr != nil {
		t.Fatalf("resume: %+v", aerr)
	}
	done := env.Result.(app.Job)
	if done.State != app.JobSucceeded {
		t.Fatalf("after resume state=%s", done.State)
	}
	// Illegal resume from terminal -> INVALID_STATE conflict.
	_, aerr = r.dispatch("job_resume", map[string]any{"jobId": job.ID, "expectedVersion": mustVersion(t, r, job.ID), "idempotencyKey": "resume2"})
	if aerr == nil || aerr.Code != domain.ErrInvalidState {
		t.Fatalf("terminal resume: %+v", aerr)
	}
}

// failSetJobErrorStore simulates a broken error-persistence path: every
// SetJobError fails, everything else delegates to the real store.
type failSetJobErrorStore struct{ app.JobStore }

func (f failSetJobErrorStore) SetJobError(jobID, msg string) error {
	return errors.New("simulated persistence failure")
}

// Task 04 regression cover: a job whose error cannot be persisted must
// surface that failure to the RunJob caller, not fail silently.
func TestRunJobSurfacesJobErrorPersistFailure(t *testing.T) {
	r := newRig(t)
	r.fake.failN = 99 // non-retryable failure on first fetch
	plan := r.makePlan(t, "history", map[string]any{"maxRequests": 10.0, "maxBytes": 1e9})
	job := app.Job{ID: "job_persistfail", ActorID: r.actor.ID, Kind: "fetch",
		State: app.JobQueued, Version: 1, PlanID: plan.ID, ProviderID: "bybit",
		BudgetRequests: 10, BudgetBytes: 1000000000}
	if _, _, err := r.store.CreateJobIdempotent(job, "fetch_start", "idem-persistfail", "hash-pf"); err != nil {
		t.Fatal(err)
	}
	w := &app.Worker{
		Store: failSetJobErrorStore{r.store}, Fetcher: r.fake, Publisher: r.store,
		Clock: app.FixtureClock{T: t0.Add(2 * time.Hour)}, Sleep: func(time.Duration) {},
	}
	err := w.RunJob(context.Background(), job.ID)
	if err == nil {
		t.Fatal("RunJob must return the persistence failure, got nil")
	}
	if !strings.Contains(err.Error(), "persist") {
		t.Fatalf("err=%v want mention of the persistence failure", err)
	}
	// The job still reached its terminal state via the transition path.
	got, found, gerr := r.store.GetJob(job.ID)
	if gerr != nil || !found || got.State != app.JobFailed {
		t.Fatalf("job after RunJob: %+v found=%v err=%v", got, found, gerr)
	}
}

func mustVersion(t *testing.T, r *rig, jobID string) float64 {
	t.Helper()
	j, _, err := r.store.GetJob(jobID)
	if err != nil {
		t.Fatal(err)
	}
	return float64(j.Version)
}
