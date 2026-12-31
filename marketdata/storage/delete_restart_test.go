package storage_test

import (
	"os"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/storage"
)

// A7 deletion/restart matrix (02 step 5, 06 A7): tombstone before
// removal, shared/reference checks, journal survives restart, coverage
// never claims deleted bytes.

func TestDeletionAndRestartMatrix(t *testing.T) {
	root := t.TempDir()
	st, err := storage.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := st.PutBytes([]byte("shared-object-content"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.RegisterBarsObject("series_1", hash, time.Unix(0, 0), time.Unix(60, 0)); err != nil {
		t.Fatal(err)
	}
	// Referenced by a manifest: physical removal must refuse.
	// WHY direct catalogue rows: the journal state machine itself is
	// covered by A2 tests; this matrix isolates deletion/reference rules.
	if _, err := st.DB.Exec(`INSERT INTO manifests(manifest_id,snapshot_id,checkpoint,created_at) VALUES('mf_1','snap_1','cur1','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO manifest_entries(manifest_id,hash,position) VALUES('mf_1',?,0)`, hash); err != nil {
		t.Fatal(err)
	}
	if err := st.TombstoneObject(hash); err != nil {
		t.Fatal(err)
	}
	if err := st.AppendDeleteJournal("del_1", "dplan_1", "actor_1", "apr_1", `["`+hash+`"]`, "TOMBSTONED"); err != nil {
		t.Fatal(err)
	}
	if err := st.RemoveUnreferencedCAS(hash); err == nil {
		t.Fatal("referenced object must not be physically removed")
	}
	// Simulate physical loss while still referenced: reads must fail
	// closed instead of reporting false coverage (02/E7).
	if err := os.Remove(st.CASPath(hash)); err != nil {
		t.Fatal(err)
	}
	window := domain.Range{
		Start: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
	}
	if _, err := st.SnapshotBars("snap_1", "series_1", window); err == nil {
		t.Fatal("snapshot with missing CAS object must fail closed on read")
	}
	// Drop the single manifest reference (modelled as committed GC unit
	// after approval; production deletes whole managed objects only).
	if _, err := st.DB.Exec(`DELETE FROM manifest_entries WHERE hash=?`, hash); err != nil {
		t.Fatal(err)
	}
	if err := st.RemoveUnreferencedCAS(hash); err == nil {
		t.Fatal("removal of already-missing CAS object should report absence")
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	// Restart: append-only journal and tombstones survive; no false
	// coverage is reconstructed from the removed object.
	st2, err := storage.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	bars, err := st2.SnapshotBars("snap_1", "series_1", window)
	if err != nil || len(bars) != 0 {
		t.Fatalf("no false coverage after deletion: bars=%v err=%v", bars, err)
	}
	entries, err := st2.AuditList(app.AuditFilter{})
	if err != nil || len(entries) != 0 {
		t.Fatalf("audit after restart=%v err=%v", entries, err)
	}
	var journalCount int
	if err := st2.DB.QueryRow(`SELECT COUNT(*) FROM delete_journal WHERE id='del_1'`).Scan(&journalCount); err != nil || journalCount != 1 {
		t.Fatalf("delete journal lost after restart: count=%d err=%v", journalCount, err)
	}
	var tombCount int
	if err := st2.DB.QueryRow(`SELECT COUNT(*) FROM tombstones WHERE hash=?`, hash).Scan(&tombCount); err != nil || tombCount != 1 {
		t.Fatalf("tombstone lost after restart: count=%d err=%v", tombCount, err)
	}
}
