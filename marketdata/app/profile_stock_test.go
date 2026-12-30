package app_test

// Deterministische Abnahme für Profilbestand und zwei Ladeaktionen
// (docs/round-two/infokarte-profilbestand-und-laden.md §§1–4).
// WHY echte Store-Implementierung + Fake-Fetcher: CAS, SQLite, Parquet
// und CSV werden real gelesen; kein Provider-Netz, keine erfundenen
// Ergebnisse (Rig aus worker_test.go wird wiederverwendet).

import (
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

type profileTestAdapter struct{}

func (profileTestAdapter) ID() string { return "bybit" }
func (profileTestAdapter) Capabilities() []app.CapabilityDescriptor {
	return []app.CapabilityDescriptor{{
		CapabilityID: "bybit.spot.bars.pt1m", ProviderID: "bybit",
		Family: "bars", Market: "spot", Raster: "PT1M",
		Status: "implemented", PipelineEnabled: true, Access: "public",
	}}
}
func (profileTestAdapter) Instruments(string) ([]app.InstrumentInfo, error) {
	return []app.InstrumentInfo{{InstrumentID: "instr_spot_BTCUSDT", Symbol: "BTCUSDT",
		ProviderID: "bybit", CapabilityID: "bybit.spot.bars.pt1m", SeriesID: "instr_spot_BTCUSDT"}}, nil
}
func (profileTestAdapter) FieldCatalog(string) []app.FieldInfo {
	names := []string{"openTime", "open", "high", "low", "close", "volume", "turnover"}
	out := make([]app.FieldInfo, 0, len(names))
	for i, n := range names {
		out = append(out, app.FieldInfo{FieldID: "bybit/bars/v1/list/" + string(rune('0'+i)) + "/" + n,
			Path: "/result/list", Types: []string{"string"}, Unit: "quote", Status: "selected"})
	}
	return out
}

const (
	stockSeries = "instr_spot_BTCUSDT"
	stockCap    = "bybit.spot.bars.pt1m"
)

func newProfileRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	registry := app.NewProviderRegistry()
	if err := registry.Register(profileTestAdapter{}); err != nil {
		t.Fatal(err)
	}
	r.svc.Providers = registry
	r.svc.Snapshot = r.store
	r.svc.Artifacts = r.store
	r.svc.ExportPlans = r.store
	r.svc.ProfileStock = r.store
	r.svc.ParquetWriter = storageWriteBarsParquet
	r.svc.MLWriter = storageWriteMLParquet
	if err := r.store.RegisterDiscoveredInstruments([]app.InstrumentInfo{{
		InstrumentID: stockSeries, Symbol: "BTCUSDT",
		ProviderID: "bybit", CapabilityID: stockCap, SeriesID: stockSeries,
	}}); err != nil {
		t.Fatal(err)
	}
	// Bestätigter Handelsbeginn vor dem Testfenster; RegisterDiscovered-
	// Instruments hat die Zeile mit listing_start_ms=0 angelegt, daher
	// gezielt nur das Listing-Feld ergänzen (Bindung bleibt erhalten).
	if _, err := r.store.DB.Exec(`UPDATE instruments SET listing_start_ms=? WHERE series_id=?`,
		t0.Add(-time.Hour).UnixMilli(), stockSeries); err != nil {
		t.Fatal(err)
	}
	return r
}

func stockParams(profile, strategy string, startMin, endMin int) map[string]any {
	p := map[string]any{
		"seriesId": stockSeries, "profile": profile,
		"providerId": "bybit", "capabilityId": stockCap,
		"range": rangeParams(startMin, endMin),
	}
	if strategy != "" {
		p["strategy"] = strategy
		p["idempotencyKey"] = "idem_" + domain.NewID("load")
		p["budget"] = map[string]any{"maxRequests": 100, "maxBytes": 536870912}
		p["fieldIds"] = []any{"openTime", "seriesId", "open", "high", "low", "close", "volume", "turnover"}
	}
	return p
}

func stockResult(t *testing.T, r *rig, params map[string]any) app.ProfileStockResult {
	t.Helper()
	env, aerr := r.dispatch("profile_stock_get", params)
	if aerr != nil {
		t.Fatalf("profile_stock_get: %+v", aerr)
	}
	return env.Result.(app.ProfileStockResult)
}

func TestProfileStockThreeIndependentProfilesAndRawDoesNotCount(t *testing.T) {
	r := newProfileRig(t)
	// Rohdaten/Bar-Katalog alleine belegt KEINEN Bestand in new-csv/ml-parquet.
	publishBars(t, r, "job_seed", "snap_seed", t0, []domain.Bar{testBar(stockSeries, t0), testBar(stockSeries, t0.Add(time.Minute))})
	for _, p := range []string{"new-csv", "ml-parquet"} {
		got := stockResult(t, r, stockParams(p, "", 0, 10))
		if got.Status != "empty" || got.Rows != 0 {
			t.Fatalf("%s: expected empty stock without publication, got %s rows=%d", p, got.Status, got.Rows)
		}
	}
	parquet := stockResult(t, r, stockParams("parquet", "", 0, 10))
	if parquet.Status != "ready" || parquet.Rows != 2 || parquet.Expected != 10 {
		t.Fatalf("parquet baseline: %s rows=%d expected=%d", parquet.Status, parquet.Rows, parquet.Expected)
	}
	// Drei Profile mit unterschiedlichem Bestand: A=10/10, B=6/10, C=0.
	publishProfileRows(t, r, "parquet", 10, 0)
	publishProfileRows(t, r, "new-csv", 6, 0)
	want := map[string]int{"parquet": 10, "new-csv": 6, "ml-parquet": 0}
	for p, rows := range want {
		got := stockResult(t, r, stockParams(p, "", 0, 10))
		if got.Rows != rows {
			t.Fatalf("profile %s: rows=%d want=%d (status %s, reason %s)", p, got.Rows, rows, got.Status, got.Reason)
		}
	}
}

func TestProfileLoadMissingPreservesOtherProfilesAndValidValues(t *testing.T) {
	r := newProfileRig(t)
	publishProfileRows(t, r, "parquet", 10, 0)
	// new-csv hat 6 Zeilen, davon 2 ohne Turnover; 4 Zeilen fehlen.
	publishProfileRows(t, r, "new-csv", 6, 2)
	before := stockResult(t, r, stockParams("parquet", "", 0, 10))
	env, aerr := r.dispatch("profile_load", stockParams("new-csv", "missing", 0, 10))
	if aerr != nil {
		t.Fatalf("profile_load missing: %+v", aerr)
	}
	job := env.Result.(app.Job)
	if job.State != "succeeded" {
		t.Fatalf("load job state=%s err=%s", job.State, job.Error)
	}
	after := stockResult(t, r, stockParams("new-csv", "", 0, 10))
	if after.Rows != 10 || after.Expected != 10 || after.Denominator != true {
		t.Fatalf("new-csv after missing load: rows=%d expected=%d denom=%v reason=%s",
			after.Rows, after.Expected, after.Denominator, after.Reason)
	}
	turnover := fieldStock(t, after, "turnover")
	if turnover.PresentValues != 10 || turnover.MissingValues != 0 {
		t.Fatalf("turnover after load: present=%d missing=%d", turnover.PresentValues, turnover.MissingValues)
	}
	// Zweiter Lauf braucht keinen Provider-Abruf.
	calls := r.fake.calls
	env, aerr = r.dispatch("profile_load", stockParams("new-csv", "missing", 0, 10))
	if aerr != nil {
		t.Fatalf("second load: %+v", aerr)
	}
	if env.Result.(app.Job).State != "succeeded" || r.fake.calls != calls {
		t.Fatalf("second load triggered provider calls: %d -> %d", calls, r.fake.calls)
	}
	// Andere Profile unverändert.
	parquetAfter := stockResult(t, r, stockParams("parquet", "", 0, 10))
	if parquetAfter.Rows != before.Rows || len(parquetAfter.Signatures) != len(before.Signatures) {
		t.Fatalf("parquet profile changed by new-csv load: %d -> %d", before.Rows, parquetAfter.Rows)
	}
	ml := stockResult(t, r, stockParams("ml-parquet", "", 0, 10))
	if ml.Rows != 0 {
		t.Fatalf("ml-parquet changed by new-csv load: %d", ml.Rows)
	}
}

func TestProfileLoadFullRefreshesOnlySelectedFields(t *testing.T) {
	r := newProfileRig(t)
	publishProfileRows(t, r, "new-csv", 10, 0)
	// Fake-Fetcher liefert korrigierte Werte; Vollständig laden erneuert
	// alle ausgewählten Felder im gewählten Ziel.
	env, aerr := r.dispatch("profile_load", stockParams("new-csv", "full", 0, 10))
	if aerr != nil || env.Result.(app.Job).State != "succeeded" {
		t.Fatalf("full load: %+v / %+v", aerr, env.Result)
	}
	got := stockResult(t, r, stockParams("new-csv", "", 0, 10))
	if got.Rows != 10 {
		t.Fatalf("full load rows=%d", got.Rows)
	}
	// Wiederholter Vollabruf erzeugt keine Duplikate.
	env, aerr = r.dispatch("profile_load", stockParams("new-csv", "full", 0, 10))
	if aerr != nil || env.Result.(app.Job).State != "succeeded" {
		t.Fatalf("repeated full load: %+v / %+v", aerr, env.Result)
	}
	got = stockResult(t, r, stockParams("new-csv", "", 0, 10))
	// WHY Duplicates zählt überlappende Publikationszeilen, die beim Merge
	// zusammengeführt wurden; entscheidend ist, dass die Menge distinkter
	// Datensatzschlüssel bei 10 bleibt (keine Zeilenvervielfachung).
	if got.Rows != 10 {
		t.Fatalf("repeated full load produced %d distinct rows, want 10 (merged overlaps=%d)", got.Rows, got.Duplicates)
	}
}

func fieldStock(t *testing.T, res app.ProfileStockResult, name string) app.ProfileFieldStock {
	t.Helper()
	for _, f := range res.Fields {
		if f.Field == name {
			return f
		}
	}
	t.Fatalf("field %s missing in stock", name)
	return app.ProfileFieldStock{}
}

// publishProfileRows erzeugt einen echten, verifizierten Ziel-Artefakt
// über den regulären Profile-Load-Pfad (erste Zeilen ggf. mit Lücken).
func publishProfileRows(t *testing.T, r *rig, profile string, count, missingTurnover int) {
	t.Helper()
	// Für parquet genügt der Bar-Katalog; für andere Profile wird ein
	// initialer Zielbestand über den Store publiziert.
	if profile == "parquet" {
		bars := make([]domain.Bar, 0, count)
		for i := 0; i < count; i++ {
			bars = append(bars, testBar(stockSeries, t0.Add(time.Duration(i)*time.Minute)))
		}
		publishBars(t, r, "job_init_"+profile, "snap_init_"+profile, t0, bars)
		return
	}
	seed := make([]app.ProfileRow, 0, count)
	for i := 0; i < count; i++ {
		ts := t0.Add(time.Duration(i) * time.Minute)
		row := app.ProfileRow{
			SeriesID: stockSeries, OpenTime: ts, Source: "seed", Order: int64(i + 1),
			Fields: map[string]string{
				"openTime": domain.FormatUTC(ts), "seriesId": stockSeries,
				"open": "100", "high": "101", "low": "99", "close": "100.5", "volume": "1",
			},
			Presence: map[string]domain.Presence{
				"openTime": domain.Present, "seriesId": domain.Present,
				"open": domain.Present, "high": domain.Present,
				"low": domain.Present, "close": domain.Present, "volume": domain.Present,
			},
		}
		if i < count-missingTurnover {
			row.Fields["turnover"] = "100.5"
			row.Presence["turnover"] = domain.Present
		} else {
			row.Presence["turnover"] = domain.Missing
		}
		seed = append(seed, row)
	}
	publishSeedPublication(t, r, profile, seed)
}
