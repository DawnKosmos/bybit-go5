package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// Job persistence for the A4 automaton (03 "Planung und Jobautomat").
// WHY optimistic version: pause/resume/cancel carry expectedVersion; a
// stale writer must conflict instead of silently overwriting (409).

func (s *Store) SavePlan(p app.Plan) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO plans(plan_id,actor_id,payload,plan_hash,expires_at,created_at)
		VALUES(?,?,?,?,?,?) ON CONFLICT(plan_id) DO NOTHING`,
		p.ID, p.ActorID, string(b), p.Hash, p.ExpiresAt.Format(time.RFC3339Nano), s.now().Format(time.RFC3339Nano))
	return err
}

func (s *Store) GetPlan(id string) (app.Plan, bool, error) {
	var payload string
	err := s.DB.QueryRow(`SELECT payload FROM plans WHERE plan_id=?`, id).Scan(&payload)
	if err == sql.ErrNoRows {
		return app.Plan{}, false, nil
	}
	if err != nil {
		return app.Plan{}, false, err
	}
	var p app.Plan
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return app.Plan{}, false, err
	}
	return p, true, nil
}

// CreateJobIdempotent inserts job + idempotency tuple atomically.
// Same (actor,op,key)+payload returns the existing job; different
// payload under the same key is KEY_REUSE (03).
func (s *Store) CreateJobIdempotent(j app.Job, operation, idemKey, payloadHash string) (app.Job, bool, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return j, false, err
	}
	defer tx.Rollback()
	var existingJob, existingHash string
	err = tx.QueryRow(`SELECT job_id,payload_hash FROM idempotency WHERE actor_id=? AND operation=? AND idem_key=?`,
		j.ActorID, operation, idemKey).Scan(&existingJob, &existingHash)
	if err == nil {
		if existingHash != payloadHash {
			return j, false, appConflict("KEY_REUSE", "idempotency key reused with different payload")
		}
		var cur app.Job
		if err := scanJobTx(tx, &cur, existingJob); err != nil {
			return j, false, err
		}
		return cur, true, nil
	}
	if err != sql.ErrNoRows {
		return j, false, err
	}
	payload, _ := json.Marshal(j.Payload)
	now := s.now().Format(time.RFC3339Nano)
	if _, err := tx.Exec(`INSERT INTO jobs(job_id,actor_id,kind,state,version,plan_id,payload,
		budget_requests,budget_bytes,provider_id,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		j.ID, j.ActorID, j.Kind, j.State, j.Version, j.PlanID, string(payload),
		j.BudgetRequests, j.BudgetBytes, j.ProviderID, now, now); err != nil {
		return j, false, err
	}
	if _, err := tx.Exec(`INSERT INTO idempotency(actor_id,operation,idem_key,payload_hash,job_id,created_at)
		VALUES(?,?,?,?,?,?)`, j.ActorID, operation, idemKey, payloadHash, j.ID, now); err != nil {
		return j, false, err
	}
	if err := tx.Commit(); err != nil {
		return j, false, err
	}
	return j, false, nil
}

func appConflict(code, msg string) error {
	return fmt.Errorf("%s: %s", code, msg)
}

func scanJobTx(tx *sql.Tx, j *app.Job, id string) error {
	var payload string
	err := tx.QueryRow(`SELECT job_id,actor_id,kind,state,version,plan_id,payload,budget_requests,
		budget_bytes,used_requests,used_bytes,retries,checkpoint,error,provider_id FROM jobs WHERE job_id=?`, id).
		Scan(&j.ID, &j.ActorID, &j.Kind, &j.State, &j.Version, &j.PlanID, &payload, &j.BudgetRequests,
			&j.BudgetBytes, &j.UsedRequests, &j.UsedBytes, &j.Retries, &j.Checkpoint, &j.Error, &j.ProviderID)
	if err != nil {
		return err
	}
	_ = json.Unmarshal([]byte(payload), &j.Payload)
	return nil
}

func (s *Store) GetJob(id string) (app.Job, bool, error) {
	var j app.Job
	var payload string
	err := s.DB.QueryRow(`SELECT job_id,actor_id,kind,state,version,plan_id,payload,budget_requests,
		budget_bytes,used_requests,used_bytes,retries,checkpoint,error,provider_id FROM jobs WHERE job_id=?`, id).
		Scan(&j.ID, &j.ActorID, &j.Kind, &j.State, &j.Version, &j.PlanID, &payload, &j.BudgetRequests,
			&j.BudgetBytes, &j.UsedRequests, &j.UsedBytes, &j.Retries, &j.Checkpoint, &j.Error, &j.ProviderID)
	if err == sql.ErrNoRows {
		return j, false, nil
	}
	if err != nil {
		return j, false, err
	}
	_ = json.Unmarshal([]byte(payload), &j.Payload)
	return j, true, nil
}

func (s *Store) ListJobs(state, provider string) ([]app.Job, error) {
	q := `SELECT job_id FROM jobs WHERE 1=1`
	args := []any{}
	if state != "" {
		q += ` AND state=?`
		args = append(args, state)
	}
	if provider != "" {
		q += ` AND provider_id=?`
		args = append(args, provider)
	}
	q += ` ORDER BY created_at, job_id`
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	out := make([]app.Job, 0, len(ids))
	for _, id := range ids {
		j, _, err := s.GetJob(id)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, nil
}

// TransitionJob moves a job to a new state iff state matches an allowed
// transition and expectedVersion matches; version increments by one.
func (s *Store) TransitionJob(jobID string, expectedVersion int64, to string) (app.Job, error) {
	cur, found, err := s.GetJob(jobID)
	if err != nil || !found {
		return cur, fmt.Errorf("job not found: %s", jobID)
	}
	if cur.Version != expectedVersion {
		return cur, fmt.Errorf("INVALID_STATE: version %d != expected %d", cur.Version, expectedVersion)
	}
	if !app.JobTransitionLegal(cur.State, to) {
		return cur, fmt.Errorf("INVALID_STATE: %s -> %s", cur.State, to)
	}
	res, err := s.DB.Exec(`UPDATE jobs SET state=?, version=version+1, updated_at=? WHERE job_id=? AND version=?`,
		to, s.now().Format(time.RFC3339Nano), jobID, expectedVersion)
	if err != nil {
		return cur, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return cur, fmt.Errorf("INVALID_STATE: concurrent transition on %s", jobID)
	}
	cur.State = to
	cur.Version++
	return cur, nil
}

func (s *Store) SetJobError(jobID, msg string) error {
	_, err := s.DB.Exec(`UPDATE jobs SET error=?, updated_at=? WHERE job_id=?`, msg, s.now().Format(time.RFC3339Nano), jobID)
	return err
}

func (s *Store) SetCheckpoint(jobID, checkpoint string) error {
	_, err := s.DB.Exec(`UPDATE jobs SET checkpoint=?, updated_at=? WHERE job_id=?`, checkpoint, s.now().Format(time.RFC3339Nano), jobID)
	return err
}

// BookBudget atomically charges one request BEFORE transport (03): an
// unclear dispatch after a crash still counts and is never refunded.
func (s *Store) BookBudget(jobID string, estBytes int64) error {
	j, found, err := s.GetJob(jobID)
	if err != nil || !found {
		return fmt.Errorf("job not found: %s", jobID)
	}
	if j.UsedRequests+1 > j.BudgetRequests {
		return fmt.Errorf("LIMIT: request budget exhausted")
	}
	if j.BudgetBytes > 0 && j.UsedBytes+estBytes > j.BudgetBytes {
		return fmt.Errorf("LIMIT: byte budget exhausted")
	}
	_, err = s.DB.Exec(`UPDATE jobs SET used_requests=used_requests+1, used_bytes=used_bytes+?, updated_at=? WHERE job_id=?`,
		estBytes, s.now().Format(time.RFC3339Nano), jobID)
	return err
}

func (s *Store) AddReservation(seriesID, utcDay, jobID string) error {
	_, err := s.DB.Exec(`INSERT INTO reservations(series_id,utc_day,job_id) VALUES(?,?,?)
		ON CONFLICT(series_id,utc_day) DO NOTHING`, seriesID, utcDay, jobID)
	if err == nil {
		// verify ownership: a conflicting row belongs to another job
		var owner string
		qerr := s.DB.QueryRow(`SELECT job_id FROM reservations WHERE series_id=? AND utc_day=?`, seriesID, utcDay).Scan(&owner)
		if qerr == nil && owner != jobID {
			return fmt.Errorf("RESERVED: %s on %s held by %s", seriesID, utcDay, owner)
		}
	}
	return err
}

// RecoverInterruptedJobs reconciles jobs left non-terminal by a dead
// process. WHY at startup: a "running" job has no live worker after a
// restart — leaving it running would claim work that nobody executes
// (task 04). Legal automaton edges drive the recovery:
//
//	running    -> failed    (no worker owns it; error recorded)
//	pausing    -> paused    (only legal edge; operator may resume)
//	cancelling -> cancelled (only legal edge)
//	retry_wait -> queued    (legal edge; safe to re-drive)
//
// Queued jobs are untouched (never started). Terminal jobs are
// untouched. Returns how many jobs were recovered; a second call right
// after returns 0 (idempotent).
func (s *Store) RecoverInterruptedJobs() (int, error) {
	target := map[string]string{
		app.JobRunning:    app.JobFailed,
		app.JobPausing:    app.JobPaused,
		app.JobCancelling: app.JobCancelled,
		app.JobRetryWait:  app.JobQueued,
	}
	recovered := 0
	var errs []error
	for from, to := range target {
		jobs, err := s.ListJobs(from, "")
		if err != nil {
			return recovered, fmt.Errorf("list %s jobs: %w", from, err)
		}
		for _, j := range jobs {
			if to == app.JobFailed || to == app.JobCancelled {
				// WHY record before transitioning: the failed/cancelled
				// state must explain itself after restart, not look like
				// an ordinary outcome. A failed write joins the returned
				// errors instead of vanishing.
				if err := s.SetJobError(j.ID, "interrupted by restart: no live worker owned this job (recovered at startup)"); err != nil {
					errs = append(errs, fmt.Errorf("record restart error for job %s: %w", j.ID, err))
				}
			}
			if _, err := s.TransitionJob(j.ID, j.Version, to); err != nil {
				errs = append(errs, fmt.Errorf("recover job %s %s->%s: %w", j.ID, from, to, err))
				continue
			}
			if app.JobTerminal(to) {
				if err := s.ReleaseReservations(j.ID); err != nil {
					errs = append(errs, fmt.Errorf("release reservations for recovered job %s: %w", j.ID, err))
				}
			}
			recovered++
		}
	}
	return recovered, errors.Join(errs...)
}

func (s *Store) ReleaseReservations(jobID string) error {
	_, err := s.DB.Exec(`DELETE FROM reservations WHERE job_id=?`, jobID)
	return err
}
