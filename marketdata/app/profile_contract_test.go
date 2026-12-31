package app_test

// Deterministische Randfälle für Profilbestand und Ladeaktionen
// (docs/round-two/infokarte-profilbestand-und-laden.md §§1/3/4).
// WHY echte Store-Implementierung + gezielte Fehlerinjektion: Lesefehler,
// Schreibfehler, Null-/Leerwerte und Doppelstart müssen sichtbar failen,
// statt einen falschen Nullbestand oder Erfolg zu melden.

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/storage"
)

// failingProfileStore leaves all reads intact and fails only publication
// writes. WHY: simulates a storage failure after a successful provider
// fetch so the old verified stock must remain readable.
type failingProfileStore struct {
	*storage.Store
	saveErr error
}

func (f failingProfileStore) SaveProfilePublication(app.ProfilePublication) error {
	return f.saveErr
}

func rawCSVPublication(t *testing.T, r *rig, csv string, schema []string, rows int) string {
	t.Helper()
	hash, err := r.store.PutBytes([]byte(csv))
	if err != nil {
		t.Fatalf("PutBytes: %v", err)
	}
	target, reason := r.svc.ResolveProfileTarget(app.ProfileTargetParams{
		SeriesID: stockSeries, ProviderID: "bybit", CapabilityID: stockCap,
		Profile: app.ProfileNewCSV, FieldIDs: schema,
	})
	if reason != "" {
		t.Fatalf("ResolveProfileTarget: %s", reason)
	}
	pub := app.ProfilePublication{
		PubID: "ppub_raw_" + domain.NewID("p"), TargetKey: target.Key(),
		ProviderID: target.ProviderID, CapabilityID: target.CapabilityID,
		SeriesID: target.SeriesID, Interval: target.Interval, Profile: app.ProfileNewCSV,
		FieldSchema: target.FieldSchema, Range: domain.Range{Start: t0, End: t0.Add(time.Duration(rows) * time.Minute)},
		ArtifactHash: hash, Rows: rows, CreatedAt: domain.FormatUTC(t0),
	}
	if err := r.store.SaveProfilePublication(pub); err != nil {
		t.Fatalf("SaveProfilePublication: %v", err)
	}
	return hash
}

func TestProfileStockZeroIsValidAndFieldStatesAreDistinct(t *testing.T) {
	allFields := []string{"openTime", "seriesId", "open", "high", "low", "close", "volume", "turnover"}
	t.Run("zero is present and empty cell is missing", func(t *testing.T) {
		// WHY "0" ist ein gültiger numerischer Messwert; "" ist ein
		// fehlender Einzelwert, kein numerisches Null.
		r := newProfileRig(t)
		csv := "openTime,seriesId,open,high,low,close,volume,turnover\n" +
			"2026-01-01T00:00:00Z,instr_spot_BTCUSDT,100,101,99,100.5,1,0\n" +
			"2026-01-01T00:01:00Z,instr_spot_BTCUSDT,100,101,99,100.5,1,\n" +
			"2026-01-01T00:02:00Z,instr_spot_BTCUSDT,100,101,99,100.5,1,12.5\n"
		rawCSVPublication(t, r, csv, allFields, 3)
		got := stockResult(t, r, stockParams(app.ProfileNewCSV, "", 0, 10))
		turnover := fieldStock(t, got, "turnover")
		if turnover.State != "missing_values" || turnover.PresentValues != 2 || turnover.MissingValues != 1 || turnover.ObservedRows != 3 || !turnover.ColumnObserved {
			t.Fatalf("zero/empty turnover: %+v", turnover)
		}
		if closeStock := fieldStock(t, got, "close"); closeStock.State != "present" || closeStock.PresentValues != 3 {
			t.Fatalf("close stock: %+v", closeStock)
		}
	})
	t.Run("missing column differs from missing values", func(t *testing.T) {
		// Ziel mit Turnover im Schema, aber ohne Turnover-Spalte im Artefakt.
		r := newProfileRig(t)
		csvNoCol := "openTime,seriesId,open,high,low,close,volume\n" +
			"2026-01-01T00:00:00Z,instr_spot_BTCUSDT,100,101,99,100.5,1\n"
		rawCSVPublication(t, r, csvNoCol, allFields, 1)
		got := stockResult(t, r, stockParams(app.ProfileNewCSV, "", 0, 10))
		st := fieldStock(t, got, "turnover")
		if st.State != "missing_column" || st.ColumnObserved || st.PresentValues != 0 || st.ObservedRows != 1 {
			t.Fatalf("missing column turnover: %+v", st)
		}
	})
	t.Run("empty stock is not a failed measurement", func(t *testing.T) {
		r := newProfileRig(t)
		got := stockResult(t, r, stockParams(app.ProfileNewCSV, "", 0, 10))
		if got.Status != "empty" || got.Rows != 0 {
			t.Fatalf("empty window: status=%s rows=%d", got.Status, got.Rows)
		}
		if st := fieldStock(t, got, "turnover"); st.State != "empty" || st.ObservedRows != 0 || st.ColumnObserved {
			t.Fatalf("empty field stock: %+v", st)
		}
	})
}

func TestProfileStockUnreadableArtifactBlocksLoad(t *testing.T) {
	r := newProfileRig(t)
	publishProfileRows(t, r, app.ProfileNewCSV, 6, 0)
	before := stockResult(t, r, stockParams(app.ProfileNewCSV, "", 0, 10))
	pubs, err := r.store.ListProfilePublications(before.Target.Key())
	if err != nil || len(pubs) != 1 {
		t.Fatalf("publications: %d %v", len(pubs), err)
	}
	// WHY CAS-Datei beschädigen (nur im Test-Tempdir): readVerified muss
	// failen, damit weder ein falscher Nullbestand noch ein Ladejob entsteht.
	p := filepath.Join(r.store.Root, "objects", pubs[0].ArtifactHash[:2], pubs[0].ArtifactHash)
	if err := os.WriteFile(p, []byte("CORRUPT"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := stockResult(t, r, stockParams(app.ProfileNewCSV, "", 0, 10))
	if got.Status != "unavailable" || got.Reason == "" {
		t.Fatalf("unreadable artifact: status=%s reason=%q", got.Status, got.Reason)
	}
	_, aerr := r.dispatch("profile_load", stockParams(app.ProfileNewCSV, "missing", 0, 10))
	if aerr == nil || aerr.Code != domain.ErrStorageBlocked {
		t.Fatalf("load with unreadable artifact should be blocked: %+v", aerr)
	}
	if r.fake.calls != 0 {
		t.Fatalf("provider was called despite unreadable artifact: %d", r.fake.calls)
	}
}

func TestProfileLoadWriteFailurePreservesOldStock(t *testing.T) {
	r := newProfileRig(t)
	publishProfileRows(t, r, app.ProfileNewCSV, 6, 0)
	before := stockResult(t, r, stockParams(app.ProfileNewCSV, "", 0, 10))
	// WHY nur SaveProfilePublication injizieren: der Lesepfad bleibt real,
	// und der alte Bestand muss nach dem Fehler unverändert lesbar sein.
	r.svc.ProfileStock = failingProfileStore{Store: r.store, saveErr: errors.New("simulated publication write failure")}
	_, aerr := r.dispatch("profile_load", stockParams(app.ProfileNewCSV, "missing", 0, 10))
	if aerr == nil || aerr.Code != domain.ErrStorageBlocked {
		t.Fatalf("expected storage blocked on write failure: %+v", aerr)
	}
	r.svc.ProfileStock = r.store
	after := stockResult(t, r, stockParams(app.ProfileNewCSV, "", 0, 10))
	if after.Rows != before.Rows || after.Status != before.Status {
		t.Fatalf("old stock lost after write failure: %d/%s -> %d/%s",
			before.Rows, before.Status, after.Rows, after.Status)
	}
}

func TestProfileLoadDoubleStartIsBlocked(t *testing.T) {
	r := newProfileRig(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	r.fake.hook = func(call int) {
		once.Do(func() {
			close(entered)
			<-release // WHY: halten, damit der zweite Start in die Doppelstart-Sperre läuft.
		})
	}
	var wg sync.WaitGroup
	var errA, errB *domain.AppError
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, errA = r.dispatch("profile_load", stockParams(app.ProfileNewCSV, "full", 0, 10))
	}()
	<-entered
	go func() {
		defer wg.Done()
		_, errB = r.dispatch("profile_load", stockParams(app.ProfileNewCSV, "full", 0, 10))
	}()
	close(release)
	wg.Wait()
	if errA != nil {
		t.Fatalf("first load: %+v", errA)
	}
	if errB == nil || errB.Code != domain.ErrInvalidState {
		t.Fatalf("second overlapping load not blocked: %+v", errB)
	}
}
