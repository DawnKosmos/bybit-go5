package app

// WHY eigene Datei (coding-best-practice: modularisieren statt kürzen):
// Provider-Auflösung und Zeitfenster-Chunking des Workers. Die gesamte
// Verantwortung wandert unverändert aus worker.go, sodass die Datei
// unter 300 Zeilen bleibt ohne Logikverlust.
import (
	"fmt"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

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
