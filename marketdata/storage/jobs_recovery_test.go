package storage

import (
	"strings"
	"testing"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// Task 04 regression cover: jobs left running by a dead process must be
// recovered visibly at startup, never left claiming to run.
func TestRecoverInterruptedJobsAfterRestart(t *testing.T) {
	root := t.TempDir()
	st, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	mkJob := func(id, state string) app.Job {
		j := app.Job{ID: id, ActorID: "actor_1", Kind: "fetch", State: app.JobQueued, Version: 1,
			ProviderID: "bybit", BudgetRequests: 10, BudgetBytes: 1000000}
		if _, _, err := st.CreateJobIdempotent(j, "fetch_start", "idem-"+id, "hash-"+id); err != nil {
			t.Fatal(err)
		}
		cur, found, err := st.GetJob(id)
		if err != nil || !found {
			t.Fatalf("get %s: found=%v err=%v", id, found, err)
		}
		for cur.State != state {
			var to string
			switch cur.State {
			case app.JobQueued:
				to = app.JobRunning
			case app.JobRunning:
				if state == app.JobRetryWait {
					to = app.JobRetryWait
				} else {
					to = app.JobPausing
				}
			default:
				t.Fatalf("no path %s -> %s", cur.State, state)
			}
			cur, err = st.TransitionJob(cur.ID, cur.Version, to)
			if err != nil {
				t.Fatal(err)
			}
		}
		return cur
	}
	mkJob("job_running", app.JobRunning)
	mkJob("job_pausing", app.JobPausing)
	mkJob("job_retry", app.JobRetryWait)
	mkJob("job_queued", app.JobQueued)
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	// Simulate restart: reopen the same catalog and recover.
	st2, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	n, err := st2.RecoverInterruptedJobs()
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("recovered=%d want 3 (running, pausing, retry_wait)", n)
	}
	check := func(id, wantState, wantErrPart string) {
		j, found, err := st2.GetJob(id)
		if err != nil || !found {
			t.Fatalf("get %s: found=%v err=%v", id, found, err)
		}
		if j.State != wantState {
			t.Fatalf("job %s state=%s want %s", id, j.State, wantState)
		}
		if wantErrPart != "" && !strings.Contains(j.Error, wantErrPart) {
			t.Fatalf("job %s error=%q want substring %q", id, j.Error, wantErrPart)
		}
	}
	check("job_running", app.JobFailed, "interrupted by restart")
	check("job_pausing", app.JobPaused, "")
	check("job_retry", app.JobQueued, "")
	check("job_queued", app.JobQueued, "")

	// Idempotent: a second recovery right after changes nothing.
	n, err = st2.RecoverInterruptedJobs()
	if err != nil || n != 0 {
		t.Fatalf("second recovery n=%d err=%v want 0/nil", n, err)
	}
}
