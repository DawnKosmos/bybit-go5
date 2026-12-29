package app

import (
	"context"
	"fmt"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// RunJob executes one fetch job: page units in order, budget booked
// before transport, rights rechecked before every unit (03), checkpoint
// at page boundaries, retry automaton per unit.
//
// Terminal mapping: all units published -> succeeded; at least one unit
// published and the rest failed/blocked -> partial; none -> failed.
// A fully covered plan has zero units and succeeds with zero requests.
func (w *Worker) RunJob(ctx context.Context, jobID string) error {
	job, found, err := w.Store.GetJob(jobID)
	if err != nil || !found {
		return fmt.Errorf("job not found: %s", jobID)
	}
	if job.Kind == "discovery" {
		return w.runDiscovery(ctx, job)
	}
	if job.Kind != "fetch" {
		return w.runProbe(ctx, job)
	}
	plan, found, err := w.Store.GetPlan(job.PlanID)
	if err != nil || !found {
		return w.finish(job, JobFailed, "plan missing")
	}
	// Reservation gate before running: overlapping series/day waits (02).
	for _, sp := range plan.Series {
		for _, fr := range sp.Fetch {
			for day := startOfDay(fr.Start); !day.After(fr.End); day = day.AddDate(0, 0, 1) {
				if err := w.Store.AddReservation(sp.SeriesID, day.Format("2006-01-02"), jobID); err != nil {
					// WHY propagate the persist failure: staying queued is
					// legitimate, but only visibly — a swallowed SetJobError
					// would hide both the wait reason and the broken store.
					if serr := w.Store.SetJobError(jobID, err.Error()+" (waiting for reservation)"); serr != nil {
						return fmt.Errorf("job %s: record reservation wait: %w (wait reason: %v)", jobID, serr, err)
					}
					return nil // stays queued; a later Start retries
				}
			}
		}
	}
	job, err = w.transition(job, JobRunning)
	if err != nil {
		return err
	}
	// Per-provider worker bound (03 start profile): one at a time.
	sem := w.provider.take(providerOf(job))
	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
	default:
		// WHY fail-visible instead of silent queueing here: the caller
		// (Start) owns scheduling; a second same-provider run in sync
		// mode is a programming error, surfaced as failed with reason.
		return w.finish(job, JobFailed, "provider worker busy")
	}

	published := 0
	units := 0
	var lastErr string
	for _, sp := range plan.Series {
		for _, chunk := range chunkRanges(sp.Fetch) {
			units++
			// Pausing/cancelling are honoured at page boundaries.
			cur, _, _ := w.Store.GetJob(jobID)
			if cur.State == JobPausing {
				nj, err := w.transition(cur, JobPaused)
				if err != nil {
					return err
				}
				_ = nj
				return nil
			}
			if cur.State == JobCancelling {
				return w.finish(cur, JobCancelled, "cancelled by actor")
			}
			// Rights recheck before the next work unit (03).
			if w.ActorRights != nil {
				rights := w.ActorRights(job.ActorID)
				if !rights["fetch"] {
					return w.pauseFor(job, "fetch right revoked before page")
				}
			}
			ok, ferr := w.fetchUnit(ctx, job, plan, sp, chunk)
			job, _, _ = w.Store.GetJob(jobID)
			if ok {
				published++
				continue
			}
			lastErr = ferr
			if job.State == JobPausing || job.State == JobCancelling {
				continue // loop top honours the transition
			}
			// Hard failure of this unit: stop, keep confirmed pages.
			break
		}
		if lastErr != "" {
			break
		}
	}
	_ = units
	switch {
	case job.State == JobPausing:
		nj, err := w.transition(job, JobPaused)
		if err != nil {
			return err
		}
		_ = nj
		return nil
	case job.State == JobCancelling:
		return w.finish(job, JobCancelled, "cancelled by actor")
	case lastErr != "":
		if published > 0 {
			return w.finish(job, JobPartial, lastErr)
		}
		return w.finish(job, JobFailed, lastErr)
	default:
		return w.finish(job, JobSucceeded, "")
	}
}

func startOfDay(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func providerOf(job Job) string {
	if job.ProviderID == "" {
		return "bybit"
	}
	return job.ProviderID
}

// fetcherFor löst den Job-Fetcher je Provider-Bindung. WHY fail-closed:
// mit gesetztem FetcherFor (Registry-Modus) ist ein fehlender Fetcher
// ein sichtbarer Fehler statt eines stillen Bybit-Fallbacks, der Daten
// des falschen Providers laden würde (Plan §4.5).
func (w *Worker) fetcherFor(job Job) (JobFetcher, error) {
	if w.FetcherFor != nil {
		if f := w.FetcherFor(providerOf(job)); f != nil {
			return f, nil
		}
		if w.Fetcher == nil {
			return nil, fmt.Errorf("no fetcher registered for provider %q", providerOf(job))
		}
		// Legacy-Einzelfetcher bleibt für den Default-Provider gültig;
		// fremde Provider ohne Registry-Fetcher schlagen sichtbar fehl.
		if providerOf(job) != "bybit" {
			return nil, fmt.Errorf("no fetcher registered for provider %q", providerOf(job))
		}
		return w.Fetcher, nil
	}
	if w.Fetcher == nil {
		return nil, fmt.Errorf("no fetcher configured")
	}
	return w.Fetcher, nil
}

// chunkRanges splits fetch ranges into provider pages of PageMinutes.
func chunkRanges(ranges []domain.Range) []domain.Range {
	var out []domain.Range
	for _, r := range ranges {
		for s := r.Start; s.Before(r.End); {
			e := s.Add(time.Duration(PageMinutes) * time.Minute)
			if e.After(r.End) {
				e = r.End
			}
			out = append(out, domain.Range{Start: s, End: e})
			s = e
		}
	}
	return out
}

// fetchUnit books budget, fetches with retries, publishes the page.
// Returns false with a fatal (non-retryable or exhausted) reason.
func (w *Worker) fetchUnit(ctx context.Context, job Job, plan Plan, sp SeriesPlan, chunk domain.Range) (bool, string) {
	estBytes := int64(chunk.End.Sub(chunk.Start)/time.Minute) * EstimatedBytesPerRow
	for attempt := 0; ; attempt++ {
		// Budget BEFORE transport; unknown sizes count (03). A refused
		// booking pauses the job with LIMIT instead of fetching anyway.
		if err := w.Store.BookBudget(job.ID, estBytes); err != nil {
			// WHY keep the pause error in the message: if pausing itself
			// failed, the LIMIT reason alone would misdescribe the state.
			if perr := w.pauseFor(job, err.Error()); perr != nil {
				return false, fmt.Sprintf("%v (pause failed: %v)", err, perr)
			}
			return false, err.Error()
		}
		fetcher, ferr := w.fetcherFor(job)
		if ferr != nil {
			return false, ferr.Error()
		}
		page, err := fetcher.FetchPage(ctx, sp.SeriesID, sp.Symbol, chunk.Start, chunk.End)
		if err == nil {
			snap := fmt.Sprintf("snap_%s_%d", job.ID, chunk.Start.UnixMilli())
			if _, perr := w.Publisher.PublishBarsPage(job.ID, sp.SeriesID, snap, domain.FormatUTC(chunk.End), page.Bars, page.Raw); perr != nil {
				return false, "publish failed: " + perr.Error()
			}
			// WHY fail the unit on checkpoint error: the page is stored,
			// but without the checkpoint a resume would re-fetch it —
			// silently continuing would hide that divergence.
			if cerr := w.Store.SetCheckpoint(job.ID, domain.FormatUTC(chunk.End)); cerr != nil {
				return false, fmt.Sprintf("checkpoint failed: %v", cerr)
			}
			return true, ""
		}
		fe, ok := err.(*FetchError)
		if !ok || !fe.Retryable || attempt >= MaxRetries {
			msg := err.Error()
			if ok {
				// WHY surface persist failures inside the message: the
				// caller (finish) persists the terminal error again, but
				// the first failed write must not vanish silently.
				if serr := w.Store.SetJobError(job.ID, msg); serr != nil {
					msg = fmt.Sprintf("%s (persisting job error failed: %v)", msg, serr)
				}
			}
			return false, msg
		}
		// retry_wait -> queued -> running with exponential backoff;
		// Retry-After is the minimum wait (03).
		cur, trErr := w.transition(job, JobRetryWait)
		if trErr != nil {
			return false, trErr.Error()
		}
		wait := BaseBackoff << uint(attempt)
		if fe.RetryAfter > wait {
			wait = fe.RetryAfter
		}
		w.sleep(wait)
		cur, trErr = w.transition(cur, JobQueued)
		if trErr != nil {
			return false, trErr.Error()
		}
		job, trErr = w.transition(cur, JobRunning)
		if trErr != nil {
			return false, trErr.Error()
		}
	}
}

// DiscoverFunc refreshes discovery (instruments) for discovery jobs.
func (w *Worker) runDiscovery(ctx context.Context, job Job) error {
	job, err := w.transition(job, JobRunning)
	if err != nil {
		return err
	}
	discover := w.Discover
	if w.DiscoverFor != nil {
		discover, err = w.DiscoverFor(providerOf(job))
		if err != nil {
			return w.finish(job, JobFailed, err.Error())
		}
	}
	if discover == nil {
		return w.finish(job, JobFailed, "no discovery source configured")
	}
	if _, err := discover(); err != nil {
		return w.finish(job, JobFailed, err.Error())
	}
	return w.finish(job, JobSucceeded, "")
}

func (w *Worker) runProbe(ctx context.Context, job Job) error {
	// WHY minimal: probes are approved single-window checks (A3/A4 gate).
	// The worker fetches one minute for the named instrument; evidence
	// persistence (coverage rows) lands with availability_probe wiring.
	seriesID, _ := job.Payload["seriesId"].(string)
	symbol, _ := job.Payload["symbol"].(string)
	startS, _ := job.Payload["start"].(string)
	start, err := domain.ParseUTC(startS)
	if err != nil {
		if rjob, rerr := w.transition(job, JobRunning); rerr == nil {
			return w.finish(rjob, JobFailed, "probe window invalid")
		}
		return w.finish(job, JobFailed, "probe window invalid")
	}
	job, err = w.transition(job, JobRunning)
	if err != nil {
		return err
	}
	if err := w.Store.BookBudget(job.ID, EstimatedBytesPerRow); err != nil {
		return w.finish(job, JobFailed, err.Error())
	}
	fetcher, ferr := w.fetcherFor(job)
	if ferr != nil {
		return w.finish(job, JobFailed, ferr.Error())
	}
	if _, err := fetcher.FetchPage(ctx, seriesID, symbol, start, start.Add(time.Minute)); err != nil {
		return w.finish(job, JobFailed, err.Error())
	}
	return w.finish(job, JobSucceeded, "")
}
