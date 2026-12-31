package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func openTemp(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, root
}

// driveToStaged runs Begin->Write->Lease->Seal->CommitRaw->Stage.
func driveToStaged(t *testing.T, s *Store, payload string) (Attempt, string) {
	t.Helper()
	a, err := s.BeginAttempt("req_1", "job_1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.WriteTemp(a.ID, []byte(payload)); err != nil {
		t.Fatal(err)
	}
	epoch, err := s.AcquireLease(a.ID, "worker-1")
	if err != nil {
		t.Fatal(err)
	}
	hash, _, err := s.Seal(a.ID, epoch)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CommitRaw(a.ID, epoch); err != nil {
		t.Fatal(err)
	}
	if err := s.Stage(a.ID, epoch, ""); err != nil {
		t.Fatal(err)
	}
	return a, hash
}

func TestJournalLifecyclePublishAtomic(t *testing.T) {
	s, _ := openTemp(t)
	a, hash := driveToStaged(t, s, `{"retCode":0,"result":{"list":[["1"]]}}`)
	epoch, err := s.AcquireLease(a.ID, "worker-1")
	if err != nil {
		t.Fatal(err)
	}
	m := Manifest{ID: "mf_1", SnapshotID: "snap_1", Checkpoint: "cur_1", Entries: []string{hash}, Parents: []string{"raw_1"}}
	if err := s.Publish(a.ID, epoch, m); err != nil {
		t.Fatal(err)
	}
	// Idempotent re-acknowledge after crash post-commit.
	if err := s.Publish(a.ID, epoch, m); err != nil {
		t.Fatalf("publish idempotent: %v", err)
	}
	got, err := s.GetAttempt(a.ID)
	if err != nil || got.State != StatePublished || got.ManifestID != "mf_1" || got.CheckpointAfter != "cur_1" {
		t.Fatalf("attempt=%+v err=%v", got, err)
	}
	parents, err := s.ParentsOf("snap_1")
	if err != nil || len(parents) != 1 || parents[0] != "raw_1" {
		t.Fatalf("parents=%v err=%v", parents, err)
	}
	if err := s.PinSnapshot("snap_1", "reader-1"); err != nil {
		t.Fatal(err)
	}
	pins, _ := s.ActivePins("snap_1")
	if len(pins) != 1 {
		t.Fatalf("pins=%v", pins)
	}
	if err := s.ReleasePin("snap_1", "reader-1"); err != nil {
		t.Fatal(err)
	}
}

func TestPublishRefusesMissingObject(t *testing.T) {
	s, _ := openTemp(t)
	a, _ := driveToStaged(t, s, "payload")
	epoch, _ := s.AcquireLease(a.ID, "worker-1")
	err := s.Publish(a.ID, epoch, Manifest{ID: "mf_bad", SnapshotID: "snap_1", Entries: []string{"deadbeef"}})
	if err == nil {
		t.Fatal("publish with missing object must fail")
	}
	got, _ := s.GetAttempt(a.ID)
	if got.State != StateStaged {
		t.Fatalf("state=%s want STAGED (no half publication)", got.State)
	}
}

func TestStaleWriterFenced(t *testing.T) {
	s, _ := openTemp(t)
	a, err := s.BeginAttempt("req_1", "job_1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.WriteTemp(a.ID, []byte("x")); err != nil {
		t.Fatal(err)
	}
	e1, _ := s.AcquireLease(a.ID, "worker-1")
	if _, err := s.AcquireLease(a.ID, "worker-2"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Seal(a.ID, e1); err == nil {
		t.Fatal("stale epoch must be fenced")
	}
}

func TestLeaseExpiryBlocksCommit(t *testing.T) {
	s, _ := openTemp(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	now := base
	s.Now = func() time.Time { return now }
	a, err := s.BeginAttempt("req_1", "job_1", "")
	if err != nil {
		t.Fatal(err)
	}
	_ = s.WriteTemp(a.ID, []byte("x"))
	epoch, _ := s.AcquireLease(a.ID, "worker-1")
	now = base.Add(LeaseTTL + time.Second)
	if _, _, err := s.Seal(a.ID, epoch); err == nil {
		t.Fatal("expired lease must block seal")
	}
}

func TestCrashBeforeSealQuarantinedOnRecover(t *testing.T) {
	s, root := openTemp(t)
	a, err := s.BeginAttempt("req_1", "job_1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.WriteTemp(a.ID, []byte("partial-body")); err != nil {
		t.Fatal(err)
	}
	s.Close() // simulate crash: no seal, no graceful state
	s2, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	rep, err := s2.Recover()
	if err != nil {
		t.Fatal(err)
	}
	if rep.QuarantinedIncomplete != 1 {
		t.Fatalf("report=%+v", rep)
	}
	got, _ := s2.GetAttempt(a.ID)
	if got.State != StateQuarantined {
		t.Fatalf("state=%s want QUARANTINED", got.State)
	}
}

func TestCrashAfterRenameHealedAndOrphanIsolated(t *testing.T) {
	s, root := openTemp(t)
	a, err := s.BeginAttempt("req_1", "job_1", "")
	if err != nil {
		t.Fatal(err)
	}
	_ = s.WriteTemp(a.ID, []byte("sealed-payload"))
	epoch, _ := s.AcquireLease(a.ID, "worker-1")
	hash, _, err := s.Seal(a.ID, epoch)
	if err != nil {
		t.Fatal(err)
	}
	// Crash between rename and catalog commit: file in CAS, journal SEALED.
	dst := s.CASPath(hash)
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		t.Fatal(err)
	}
	att, _ := s.GetAttempt(a.ID)
	if err := os.Rename(s.tempPath(att.TempID), dst); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tmp", "stray-orphan"), []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s2, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	rep, err := s2.Recover()
	if err != nil {
		t.Fatal(err)
	}
	if rep.CommittedHealed != 1 {
		t.Fatalf("healed=%d report=%+v", rep.CommittedHealed, rep)
	}
	if rep.IsolatedOrphans != 1 {
		t.Fatalf("orphans=%d report=%+v", rep.IsolatedOrphans, rep)
	}
	got, _ := s2.GetAttempt(a.ID)
	if got.State != StateRawCommitted {
		t.Fatalf("state=%s want RAW_COMMITTED after heal", got.State)
	}
	if _, err := os.Stat(filepath.Join(root, "quarantine", "stray-orphan")); err != nil {
		t.Fatalf("orphan not isolated: %v", err)
	}
}

func TestCASDedupAndBackupRestore(t *testing.T) {
	s, _ := openTemp(t)
	h1, err := s.PutBytes([]byte("alpha"))
	if err != nil {
		t.Fatal(err)
	}
	h2, err := s.PutBytes([]byte("beta"))
	if err != nil {
		t.Fatal(err)
	}
	h1b, err := s.PutBytes([]byte("alpha")) // dedup, same content
	if err != nil || h1b != h1 {
		t.Fatalf("dedup hash %s vs %s err=%v", h1b, h1, err)
	}
	logical, n, err := s.StorageBytes()
	if err != nil || n != 2 || logical != 9 {
		t.Fatalf("storage bytes=%d logical=%d err=%v", n, logical, err)
	}
	backupDir := filepath.Join(t.TempDir(), "backup")
	if err := s.Backup(backupDir); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "restored")
	count, err := Restore(backupDir, target)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("restore count=%d", count)
	}
	rs, err := Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	if err := rs.VerifyObject(h2); err != nil {
		t.Fatalf("restored object corrupt: %v", err)
	}
	// Restore into non-empty target must refuse.
	if _, err := Restore(backupDir, target); err == nil {
		t.Fatal("restore into non-empty target must refuse")
	}
}

func TestCatalogOpsViaService(t *testing.T) {
	s, _ := openTemp(t)
	a, hash := driveToStaged(t, s, "catalog-payload")
	epoch, _ := s.AcquireLease(a.ID, "worker-1")
	if err := s.Publish(a.ID, epoch, Manifest{ID: "mf_1", SnapshotID: "snap_1", Entries: []string{hash}, Parents: []string{"raw_1"}}); err != nil {
		t.Fatal(err)
	}
	svc := app.NewService(app.FixtureClock{T: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
	svc.Catalog = s
	actor := app.Actor{ID: "actor_reader", Rights: map[string]bool{"read": true}}
	env, aerr := svc.Dispatch(app.Request{OperationID: "catalog_list", Actor: actor, Params: map[string]any{}})
	if aerr != nil {
		t.Fatalf("catalog_list: %+v", aerr)
	}
	list, ok := env.Result.(app.CatalogListResult)
	if !ok || len(list.Items) != 1 || list.Items[0].Hash != hash {
		t.Fatalf("result=%#v", env.Result)
	}
	env, aerr = svc.Dispatch(app.Request{OperationID: "artifact_get", Actor: actor, Params: map[string]any{"artifactId": hash}})
	if aerr != nil {
		t.Fatalf("artifact_get: %+v", aerr)
	}
	env, aerr = svc.Dispatch(app.Request{OperationID: "artifact_get", Actor: actor, Params: map[string]any{"artifactId": domain.NewID("art")}})
	if aerr == nil || aerr.Code != domain.ErrNotFound {
		t.Fatalf("expected NOT_FOUND, got %+v", aerr)
	}
	_ = env
	env, aerr = svc.Dispatch(app.Request{OperationID: "lineage_get", Actor: actor, Params: map[string]any{"artifactId": "snap_1", "direction": "parents"}})
	if aerr != nil {
		t.Fatalf("lineage_get: %+v", aerr)
	}
	lin := env.Result.(app.LineageResult)
	if len(lin.Items) != 1 || lin.Items[0] != "raw_1" {
		t.Fatalf("lineage=%+v", lin)
	}
	env, aerr = svc.Dispatch(app.Request{OperationID: "storage_get", Actor: actor, Params: map[string]any{}})
	if aerr != nil {
		t.Fatalf("storage_get: %+v", aerr)
	}
	st := env.Result.(app.StorageResult)
	if st.Objects != 1 || st.LogicalBytes != int64(len("catalog-payload")) {
		t.Fatalf("storage=%+v", st)
	}
}
