package app_test

// Deterministische Reproduktion des Live-Panics vom 30.12.2026:
// ein Anbieter liefert eine gültige, aber leere Seite (0 Bars, kein Fehler).
// WHY echte Store-/Worker-/Parquet-Kette: publi/acatalog und Zielartefakt
// müssen in diesem Fall erzeugt bzw. aktualisiert werden, statt mit einem
// parquet-go-Panic die HTTP-Verbindung abzubrechen (NetworkError im Browser).

import (
	"context"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/outputs"
)

type emptyPageFetcher struct {
	calls int
	empty bool
}

func (f *emptyPageFetcher) FetchPage(ctx context.Context, seriesID, symbol string, start, end time.Time) (app.FetchedPage, error) {
	f.calls++
	if f.empty {
		return app.FetchedPage{Bars: nil, Raw: []byte(`{"retCode":0,"result":{"list":[]}}`), StatusCode: 200}, nil
	}
	var bars []domain.Bar
	for t := start; t.Before(end); t = t.Add(time.Minute) {
		bars = append(bars, testBar(seriesID, t))
	}
	return app.FetchedPage{Bars: bars, Raw: []byte(`{"retCode":0}`), StatusCode: 200}, nil
}

func TestProfileLoadWithEmptyProviderPageCreatesCatalogAndUpdatesOnLaterLoad(t *testing.T) {
	r := newProfileRig(t)
	empty := &emptyPageFetcher{empty: true}
	r.svc.Worker.Fetcher = empty
	const minutes = 200 // eine Provider-Seite
	params := stockParams(app.ProfileParquet, "full", 0, minutes)
	env, aerr := r.dispatch("profile_load", params)
	if aerr != nil {
		t.Fatalf("empty page must not abort the load: %+v", aerr)
	}
	if job := env.Result.(app.Job); job.State != "succeeded" {
		t.Fatalf("empty page job: state=%s error=%s", job.State, job.Error)
	}
	if empty.calls != 1 {
		t.Fatalf("expected one provider page, got %d", empty.calls)
	}
	first := stockResult(t, r, stockParams(app.ProfileParquet, "", 0, minutes))
	if first.Status != "empty" || first.Rows != 0 || len(first.Publications) != 1 {
		t.Fatalf("empty page must still create the target publication: status=%s rows=%d pubs=%d",
			first.Status, first.Rows, len(first.Publications))
	}
	// Zweiter Lauf mit Daten aktualisiert denselben Zielbestand ohne Duplikate.
	full := &emptyPageFetcher{empty: false}
	r.svc.Worker.Fetcher = full
	env, aerr = r.dispatch("profile_load", stockParams(app.ProfileParquet, "full", 0, minutes))
	if aerr != nil || env.Result.(app.Job).State != "succeeded" {
		t.Fatalf("update load: %+v / %+v", aerr, env.Result)
	}
	second := stockResult(t, r, stockParams(app.ProfileParquet, "", 0, minutes))
	// WHY Duplicates zählt überlappende Zeilen aus Bar-Katalog und
	// Zielpublikation, die beim Merge zu genau `minutes` Schlüsseln
	// zusammengeführt werden (keine Zeilenvervielfachung).
	if second.Rows != minutes || second.Duplicates != minutes || len(second.Publications) != 2 {
		t.Fatalf("update did not fill target cleanly: rows=%d dup=%d pubs=%d",
			second.Rows, second.Duplicates, len(second.Publications))
	}
}

// WHY ml-parquet ist eine datensatzspezifische A6-Projektion (MLExample mit
// FeatureBars=1), kein allgemeines Infokarten-Downloadprofil. Die Infokarte
// bietet nur parquet und new-csv an; A6-Export/Curate bleiben unverändert.
func TestInfocardProfilesExcludeMLParquetButA6DatasetProfilesStayIntact(t *testing.T) {
	r := newProfileRig(t)
	target, reason := r.svc.ResolveProfileTarget(app.ProfileTargetParams{
		SeriesID: stockSeries, ProviderID: "bybit", CapabilityID: stockCap,
		Profile: "ml-parquet", FieldIDs: []string{"openTime", "seriesId", "close"},
	})
	if reason == "" || target.Profile != "" {
		t.Fatalf("infocard must reject ml-parquet target, got %+v / %q", target, reason)
	}
	if !outputs.DatasetProfiles["ml-parquet"] {
		t.Fatal("A6 ML dataset profile must remain available outside the infocard")
	}
	if !outputs.DatasetProfiles[app.ProfileParquet] || !outputs.DatasetProfiles[app.ProfileNewCSV] {
		t.Fatal("infocard dataset profiles missing from outputs registry")
	}
}
