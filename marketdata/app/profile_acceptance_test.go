package app_test

// Abschließende Backend-Abnahme (docs/round-two/infokarte-profilbestand-
// und-laden.md, Tabelle „Abschließende Abnahme"):
// Teilauswahl, angrenzende Zeiträume und fehlgeschlagener Abruf dürfen
// keinen gültigen Bestand verändern. WHY echte Store- und Fake-Fetcher-
// Kette: dieselben Wege wie im Produktivbetrieb, kein Mock der Speicher layer.

import (
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func TestProfileLoadPreservesUnselectedFieldsAndAdjacentRanges(t *testing.T) {
	r := newProfileRig(t)
	// 10 Zeilen mit Turnover als Bestand des 8-Feld-Ziels.
	publishProfileRows(t, r, app.ProfileNewCSV, 10, 0)
	before := stockResult(t, r, stockParams(app.ProfileNewCSV, "", 0, 10))
	if before.Rows != 10 || fieldStock(t, before, "turnover").PresentValues != 10 {
		t.Fatalf("seed stock: rows=%d turnover=%+v", before.Rows, fieldStock(t, before, "turnover"))
	}
	// Ladeauftrag nur für die ersten 5 Minuten und ohne Turnover im Schema.
	subset := stockParams(app.ProfileNewCSV, "missing", 0, 5)
	subset["fieldIds"] = []any{"openTime", "seriesId", "open", "high", "low", "close", "volume"}
	env, aerr := r.dispatch("profile_load", subset)
	if aerr != nil || env.Result.(app.Job).State != "succeeded" {
		t.Fatalf("subset load: %+v / %+v", aerr, env.Result)
	}
	// WHY ein anderes Feld-Schema ist ein eigenes Ziel mit leerem Bestand:
	// für dieses Ziel ist ein Provider-Abruf zulässig; entscheidend ist,
	// dass das ursprüngliche 8-Feld-Ziel dadurch nicht verändert wird.
	// 8-Feld-Ziel und angrenzender Zeitraum bleiben unberührt.
	after := stockResult(t, r, stockParams(app.ProfileNewCSV, "", 0, 10))
	if after.Rows != 10 || fieldStock(t, after, "turnover").PresentValues != 10 {
		t.Fatalf("seed target changed by subset load: rows=%d turnover=%+v",
			after.Rows, fieldStock(t, after, "turnover"))
	}
	if after.Target.Key() != before.Target.Key() {
		t.Fatal("target key changed unexpectedly")
	}
	// Ein Teilzeitraum im selben Ziel verändert die Zeilen danach nicht.
	partial := stockParams(app.ProfileNewCSV, "full", 0, 5)
	env, aerr = r.dispatch("profile_load", partial)
	if aerr != nil || env.Result.(app.Job).State != "succeeded" {
		t.Fatalf("partial range load: %+v / %+v", aerr, env.Result)
	}
	whole := stockResult(t, r, stockParams(app.ProfileNewCSV, "", 0, 10))
	if whole.Rows != 10 || len(whole.Gaps) > 0 {
		t.Fatalf("adjacent range lost after partial load: rows=%d gaps=%v", whole.Rows, whole.Gaps)
	}
	// Angrenzende Minuten [5,10) tragen weiterhin ihre ursprünglichen Werte.
	pubs, err := r.store.ListProfilePublications(whole.Target.Key())
	if err != nil || len(pubs) != 2 {
		t.Fatalf("expected 2 publications for the 8-field target (seed + partial), got %d (%v)", len(pubs), err)
	}
	adjacent := domain.Range{Start: t0.Add(5 * time.Minute), End: t0.Add(10 * time.Minute)}
	if !pubs[0].Range.Overlaps(adjacent) {
		t.Fatalf("seed publication no longer covers adjacent range: %v", pubs[0].Range)
	}
	subsetRead := stockParams(app.ProfileNewCSV, "", 0, 5)
	subsetRead["fieldIds"] = subset["fieldIds"]
	subsetStock := stockResult(t, r, subsetRead)
	if subsetStock.Target.Key() == whole.Target.Key() {
		t.Fatal("subset target must have a distinct field-schema key")
	}
	if subsetStock.Rows != 5 {
		t.Fatalf("subset target rows=%d want 5", subsetStock.Rows)
	}
}

func TestProfileLoadFailedFetchKeepsOldStock(t *testing.T) {
	r := newProfileRig(t)
	publishProfileRows(t, r, app.ProfileNewCSV, 6, 0)
	before := stockResult(t, r, stockParams(app.ProfileNewCSV, "", 0, 10))
	r.fake.failN = 1
	r.fake.retry = false
	env, aerr := r.dispatch("profile_load", stockParams(app.ProfileNewCSV, "full", 0, 10))
	if aerr != nil {
		t.Fatalf("load returned hard error instead of failed job: %+v", aerr)
	}
	if env.Result.(app.Job).State != "failed" {
		t.Fatalf("expected failed job, got %+v", env.Result)
	}
	pubs, err := r.store.ListProfilePublications(before.Target.Key())
	if err != nil || len(pubs) != 1 {
		t.Fatalf("failed load published a new artifact: %d (%v)", len(pubs), err)
	}
	after := stockResult(t, r, stockParams(app.ProfileNewCSV, "", 0, 10))
	if after.Rows != before.Rows || after.Status != before.Status {
		t.Fatalf("old stock lost after failed fetch: %d/%s -> %d/%s",
			before.Rows, before.Status, after.Rows, after.Status)
	}
}
