package app

import (
	"context"
	"log"
	"runtime"
	"sync"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// Job states (03 "Planung und Jobautomat").
const (
	JobQueued     = "queued"
	JobRunning    = "running"
	JobRetryWait  = "retry_wait"
	JobPausing    = "pausing"
	JobPaused     = "paused"
	JobCancelling = "cancelling"
	JobCancelled  = "cancelled"
	JobSucceeded  = "succeeded"
	JobPartial    = "partial"
	JobFailed     = "failed"
)

// JobTransitionLegal is the complete automaton edge set of 03. Terminal
// states have no outgoing edges (a new job references its predecessor).
func JobTransitionLegal(from, to string) bool {
	switch from {
	case JobQueued:
		return to == JobRunning || to == JobPausing || to == JobCancelling
	case JobRunning:
		return to == JobRetryWait || to == JobPausing || to == JobCancelling ||
			to == JobSucceeded || to == JobPartial || to == JobFailed
	case JobRetryWait:
		return to == JobQueued || to == JobPausing || to == JobCancelling
	case JobPausing:
		return to == JobPaused
	case JobPaused:
		return to == JobQueued || to == JobCancelling
	case JobCancelling:
		return to == JobCancelled
	}
	return false
}

func JobTerminal(state string) bool {
	switch state {
	case JobSucceeded, JobPartial, JobFailed, JobCancelled:
		return true
	}
	return false
}

const (
	MaxRetries        = 3
	BaseBackoff       = 1 * time.Second
	MaxWorkersTotal   = 2
	MaxWorkersPerProv = 1
)

// FetchError classifies a page failure for the retry automaton (03):
// timeout/429/server error retry; schema/auth/input never retry.
type FetchError struct {
	Retryable  bool
	RetryAfter time.Duration
	Message    string
	Code       string // provider code or LIMIT etc, for the job error note
}

func (e *FetchError) Error() string { return e.Message }

// FetchedPage is one provider page as the worker consumes it.
type FetchedPage struct {
	Bars       []domain.Bar
	Raw        []byte
	StatusCode int
}

// JobFetcher fetches one page for the worker (provider port).
type JobFetcher interface {
	FetchPage(ctx context.Context, seriesID, symbol string, start, end time.Time) (FetchedPage, error)
}

// Publisher stores one fetched page (raw capture + bars -> manifest).
type Publisher interface {
	PublishBarsPage(parentJob, seriesID, snapshotID, checkpoint string, bars []domain.Bar, raw []byte) (string, error)
}

// JobStore is the persistence port for plans/jobs (storage implements).
type JobStore interface {
	SavePlan(p Plan) error
	GetPlan(id string) (Plan, bool, error)
	CreateJobIdempotent(j Job, operation, idemKey, payloadHash string) (Job, bool, error)
	GetJob(id string) (Job, bool, error)
	ListJobs(state, provider string) ([]Job, error)
	TransitionJob(jobID string, expectedVersion int64, to string) (Job, error)
	SetJobError(jobID, msg string) error
	SetCheckpoint(jobID, checkpoint string) error
	BookBudget(jobID string, estBytes int64) error
	AddReservation(seriesID, utcDay, jobID string) error
	ReleaseReservations(jobID string) error
}

type Job struct {
	ID             string         `json:"jobId"`
	ActorID        string         `json:"actorId"`
	Kind           string         `json:"kind"` // fetch|probe
	State          string         `json:"state"`
	Version        int64          `json:"version"`
	PlanID         string         `json:"planId,omitempty"`
	Payload        map[string]any `json:"payload,omitempty"`
	BudgetRequests int64          `json:"budgetRequests"`
	BudgetBytes    int64          `json:"budgetBytes"`
	UsedRequests   int64          `json:"usedRequests"`
	UsedBytes      int64          `json:"usedBytes"`
	Retries        int            `json:"retries"`
	Checkpoint     string         `json:"checkpoint,omitempty"`
	Error          string         `json:"error,omitempty"`
	ProviderID     string         `json:"providerId"`
}

// Worker executes fetch jobs page by page. WHY synchronous option:
// production runs jobs on the bounded worker pool; tests drive RunJob
// deterministically against fakes (no goroutine timing in assertions).
type Worker struct {
	Store       JobStore
	Fetcher     JobFetcher
	Publisher   Publisher
	Clock       Clock
	Sleep       func(time.Duration)
	Synchronous bool
	ActorRights func(actorID string) map[string]bool
	Discover    func() ([]InstrumentInfo, error)
	// DiscoverFor löst Discovery nach Job-Provider (Plan §4.5).
	// Nil ⇒ Discover (Legacy); unbekannter Provider ⇒ sichtbarer Fehler.
	DiscoverFor func(providerID string) (func() ([]InstrumentInfo, error), error)
	// FetcherFor löst den Fetcher je Job-Provider aus der Registry
	// (Provider-Plan P1). WHY statt Einzelfeld: ein Job trägt seine
	// Provider-Bindung aus dem Plan; der Worker darf nie still mit dem
	// Default-Fetcher eines anderen Providers laden. Nil ⇒ Fetcher
	// (Legacy-Bestand/Tests) wird für jeden Provider verwendet.
	FetcherFor func(providerID string) JobFetcher

	mu       sync.Mutex
	running  map[string]context.CancelFunc
	provider semaphores
}

type semaphores struct {
	mu sync.Mutex
	m  map[string]chan struct{}
}

func (s *semaphores) take(provider string) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]chan struct{}{}
	}
	ch, ok := s.m[provider]
	if !ok {
		ch = make(chan struct{}, MaxWorkersPerProv)
		s.m[provider] = ch
	}
	return ch
}

func (w *Worker) sleep(d time.Duration) {
	if w.Sleep != nil {
		w.Sleep(d)
		return
	}
	time.Sleep(d)
}

// Start launches the job (or runs it synchronously in tests).
// WHY log instead of returning the RunJob error: Start has no error
// return (stable public interface), but a failed job must never vanish
// silently — RunJob persists the terminal state/error where possible,
// and anything it could not persist is logged here (task 04).
func (w *Worker) Start(jobID string) {
	if w.Synchronous {
		if err := w.RunJob(context.Background(), jobID); err != nil {
			log.Printf("worker: job %s finished with error: %v", jobID, err)
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.mu.Lock()
	if w.running == nil {
		w.running = map[string]context.CancelFunc{}
	}
	w.running[jobID] = cancel
	w.mu.Unlock()
	go func() {
		defer cancel()
		if err := w.RunJob(ctx, jobID); err != nil {
			log.Printf("worker: job %s finished with error: %v", jobID, err)
		}
	}()
}

var _ = runtime.GOOS
