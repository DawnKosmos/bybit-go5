package app_test

// Hilfsfunktionen für die Profilbestand-Tests: echte CAS-/SQLite-
// Publikationen und Parquet/ML-Writer, keine Mocks der Speicherschicht.
// WHY eigene Datei: die Testfälle bleiben lesbar und unter 300 Zeilen.

import (
	"bytes"
	"io"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/compute"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/outputs"
	"github.com/DawnKosmos/bybit-go5/marketdata/storage"
)

func storageWriteBarsParquet(w io.Writer, bars []domain.Bar) error {
	return storage.WriteBarsParquet(w, bars)
}

func storageWriteMLParquet(w io.Writer, examples []compute.MLExample) error {
	return storage.WriteMLParquet(w, examples)
}

func publishBars(t *testing.T, r *rig, jobID, snapID string, at time.Time, bars []domain.Bar) {
	t.Helper()
	if _, err := r.store.PublishBarsPage(jobID, stockSeries, snapID, domain.FormatUTC(at.Add(time.Hour)), bars,
		[]byte(`{"retCode":0,"seed":true}`)); err != nil {
		t.Fatalf("PublishBarsPage: %v", err)
	}
}

func publishSeedPublication(t *testing.T, r *rig, profile string, rows []app.ProfileRow) {
	t.Helper()
	var data []byte
	var err error
	fields := []string{"openTime", "seriesId", "open", "high", "low", "close", "volume", "turnover"}
	bars := make([]domain.Bar, 0, len(rows))
	for _, row := range rows {
		end, aerr := domain.AddInterval(row.OpenTime, domain.IntervalPT1M)
		if aerr != nil {
			t.Fatal(aerr)
		}
		b := domain.Bar{SeriesID: row.SeriesID, OpenTime: row.OpenTime, EndExclusive: end,
			Presence: map[string]domain.Presence{}}
		for _, f := range []string{"open", "high", "low", "close", "volume", "turnover"} {
			b.Presence[f] = row.Presence[f]
			if b.Presence[f] == domain.Present {
				switch f {
				case "open":
					b.Open = row.Fields[f]
				case "high":
					b.High = row.Fields[f]
				case "low":
					b.Low = row.Fields[f]
				case "close":
					b.Close = row.Fields[f]
				case "volume":
					b.Volume = row.Fields[f]
				case "turnover":
					b.Turnover = row.Fields[f]
				}
			}
		}
		bars = append(bars, b)
	}
	switch profile {
	case app.ProfileNewCSV:
		data, err = outputs.WriteNewCSV(bars, fields)
	case app.ProfileParquet:
		var buf bytes.Buffer
		err = storage.WriteBarsParquet(&buf, bars)
		data = buf.Bytes()
	case app.ProfileMLParquet:
		var buf bytes.Buffer
		examples := make([]compute.MLExample, 0, len(bars))
		for _, b := range bars {
			ex := compute.MLExample{SeriesID: b.SeriesID, DecisionTime: b.OpenTime,
				FeatureStart: b.OpenTime, FeatureBars: 1, Mode: "bar", Features: map[string]*string{}}
			for name, v := range map[string]string{
				"open": b.Open, "high": b.High, "low": b.Low,
				"close": b.Close, "volume": b.Volume, "turnover": b.Turnover,
			} {
				if b.Presence[name] == domain.Present {
					val := v
					ex.Features[name] = &val
				}
			}
			examples = append(examples, ex)
		}
		err = storage.WriteMLParquet(&buf, examples)
		data = buf.Bytes()
	}
	if err != nil {
		t.Fatalf("render seed %s: %v", profile, err)
	}
	hash, err := r.store.PutBytes(data)
	if err != nil {
		t.Fatalf("PutBytes: %v", err)
	}
	target, reason := r.svc.ResolveProfileTarget(app.ProfileTargetParams{
		SeriesID: stockSeries, ProviderID: "bybit", CapabilityID: stockCap,
		Profile: profile, FieldIDs: fields,
	})
	if reason != "" {
		t.Fatalf("ResolveProfileTarget: %s", reason)
	}
	start := rows[0].OpenTime
	end := rows[len(rows)-1].OpenTime.Add(time.Minute)
	pub := app.ProfilePublication{
		PubID: "ppub_seed_" + profile, TargetKey: target.Key(),
		ProviderID: target.ProviderID, CapabilityID: target.CapabilityID,
		SeriesID: target.SeriesID, Interval: target.Interval, Profile: profile,
		FieldSchema: target.FieldSchema, Range: domain.Range{Start: start, End: end},
		ArtifactHash: hash, Rows: len(rows), CreatedAt: domain.FormatUTC(t0),
	}
	if err := r.store.SaveProfilePublication(pub); err != nil {
		t.Fatalf("SaveProfilePublication: %v", err)
	}
}
