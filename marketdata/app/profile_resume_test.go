package app_test

// Abnahme für „keine selbst gesetzte Budgetgrenze" und Wiederaufnahme
// nach Abbruch/Crash (Lernbeispiel
// docs/round-two/keine-selbstgesetzten-budgets.md).
// WHY echte Store-/Worker-/Parquet-Kette: bereits publizierte Seiten
// müssen im Bar-Katalog stehen und beim nächsten Lauf nur die restlichen
// Minuten nachladen, ohne manuelle Zeitraumzerlegung.

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// failAfterFetcher publishes K complete pages and then fails hard, so
// the worker finishes as partial with durable catalog pages.
type failAfterFetcher struct {
	pages int
	calls int
}

func (f *failAfterFetcher) FetchPage(ctx context.Context, seriesID, symbol string, start, end time.Time) (app.FetchedPage, error) {
	f.calls++
	if f.calls > f.pages {
		return app.FetchedPage{}, &app.FetchError{Retryable: false, Code: "SIMULATED_ABORT", Message: "simulated provider abort"}
	}
	var bars []domain.Bar
	for t := start; t.Before(end); t = t.Add(time.Minute) {
		bars = append(bars, testBar(seriesID, t))
	}
	return app.FetchedPage{Bars: bars, Raw: []byte(fmt.Sprintf(`{"retCode":0,"start":%d}`, start.UnixMilli())), StatusCode: 200}, nil
}

func TestProfileLoadHasNoSelfImposedRequestBudget(t *testing.T) {
	r := newProfileRig(t)
	// 15 Tage = 21.600 Minuten = 108 Provider-Seiten > alte 100-Request-Schranke.
	params := stockParams(app.ProfileNewCSV, "full", 0, 15*24*60)
	env, aerr := r.dispatch("profile_load", params)
	if aerr != nil {
		t.Fatalf("large range rejected by artificial budget: %+v", aerr)
	}
	if env.Result.(app.Job).State != "succeeded" {
		t.Fatalf("large range job: %+v", env.Result)
	}
	if r.fake.calls <= 100 {
		t.Fatalf("expected >100 provider pages, got %d", r.fake.calls)
	}
	got := stockResult(t, r, stockParams(app.ProfileNewCSV, "", 0, 15*24*60))
	if got.Rows != 15*24*60 || len(got.Gaps) != 0 {
		t.Fatalf("large range incomplete: rows=%d gaps=%d", got.Rows, len(got.Gaps))
	}
}

func TestProfileLoadResumesRemainingPagesFromCatalogAfterAbort(t *testing.T) {
	r := newProfileRig(t)
	const minutes = 3 * 200 // 3 Provider-Seiten
	params := stockParams(app.ProfileParquet, "full", 0, minutes)
	broken := &failAfterFetcher{pages: 2}
	r.svc.Worker.Fetcher = broken
	env, aerr := r.dispatch("profile_load", params)
	if aerr != nil {
		t.Fatalf("aborted load returned hard error: %+v", aerr)
	}
	if env.Result.(app.Job).State != "partial" {
		t.Fatalf("expected partial job, got %+v", env.Result)
	}
	if broken.calls != 3 || r.svc.Worker.Fetcher == nil {
		t.Fatalf("abort did not stop after third page: calls=%d", broken.calls)
	}
	// Katalog hält die zwei bestätigten Seiten; der Rest fehlt im Ziel.
	mid := stockResult(t, r, stockParams(app.ProfileParquet, "", 0, minutes))
	if mid.Rows != 2*200 || len(mid.Gaps) != 1 {
		t.Fatalf("catalog pages not visible after abort: rows=%d gaps=%v", mid.Rows, mid.Gaps)
	}
	// Wiederaufnahme: nur die restliche Seite wird beim Provider geholt.
	r.svc.Worker.Fetcher = r.fake
	resume := stockParams(app.ProfileParquet, "missing", 0, minutes)
	env, aerr = r.dispatch("profile_load", resume)
	if aerr != nil || env.Result.(app.Job).State != "succeeded" {
		t.Fatalf("resume load: %+v / %+v", aerr, env.Result)
	}
	if r.fake.calls != 1 {
		t.Fatalf("resume re-fetched already stored pages: %d calls, want 1", r.fake.calls)
	}
	done := stockResult(t, r, stockParams(app.ProfileParquet, "", 0, minutes))
	if done.Rows != minutes || len(done.Gaps) != 0 {
		t.Fatalf("resume did not finish target: rows=%d gaps=%v", done.Rows, done.Gaps)
	}
}
