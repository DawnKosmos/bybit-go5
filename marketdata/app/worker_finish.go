package app

// WHY this file (300-line rule): terminal-state helpers moved out of
// worker.go unchanged; error propagation stays identical (task 04).

import (
	"errors"
	"fmt"
)

func (w *Worker) transition(job Job, to string) (Job, error) {
	return w.Store.TransitionJob(job.ID, job.Version, to)
}

func (w *Worker) pauseFor(job Job, reason string) error {
	// WHY errors.Join: a failed pause must report every broken step, not
	// the last one — silently dropping SetJobError/ReleaseReservations
	// failures left jobs paused-without-error or still holding
	// reservations (task 04).
	var errs []error
	if err := w.Store.SetJobError(job.ID, reason); err != nil {
		errs = append(errs, fmt.Errorf("set job error: %w", err))
	}
	cur := job
	var err error
	if cur.State == JobRunning || cur.State == JobQueued || cur.State == JobRetryWait {
		if cur, err = w.transition(cur, JobPausing); err != nil {
			return errors.Join(append(errs, err)...)
		}
	}
	if _, err = w.transition(cur, JobPaused); err != nil {
		errs = append(errs, err)
	}
	if err := w.Store.ReleaseReservations(job.ID); err != nil {
		errs = append(errs, fmt.Errorf("release reservations: %w", err))
	}
	return errors.Join(errs...)
}

func (w *Worker) finish(job Job, state, msg string) error {
	// WHY errors.Join: the terminal error must reach the caller even
	// when persisting it failed — a job that failed without a trace is
	// exactly the silent failure task 04 forbids.
	var errs []error
	if err := w.Store.SetJobError(job.ID, msg); err != nil {
		errs = append(errs, fmt.Errorf("set job error: %w", err))
	}
	if err := w.Store.ReleaseReservations(job.ID); err != nil {
		errs = append(errs, fmt.Errorf("release reservations: %w", err))
	}
	if _, err := w.transition(job, state); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
