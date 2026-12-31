package storage

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// Manifest is the atomic publish unit (02 F6 STAGED -> PUBLISHED): entries,
// edges, checkpoint and attempt state commit in ONE SQLite transaction.
// Readers never see a half publication; crash before commit reuses or
// isolates staging objects, crash after commit is acknowledged idempotently.
type Manifest struct {
	ID         string
	SnapshotID string
	Checkpoint string   // karrier for the next page cursor
	Entries    []string // object hashes in position order
	Parents    []string // edge parents (kind=parent) pointing at SnapshotID
}

// Publish verifies every entry object first, then commits atomically.
func (s *Store) Publish(attemptID string, epoch int64, m Manifest) error {
	a, err := s.GetAttempt(attemptID)
	if err != nil {
		return err
	}
	if err := s.checkLease(a, epoch); err != nil {
		return err
	}
	if a.State == StatePublished && a.ManifestID == m.ID {
		return nil // idempotent acknowledgement after crash post-commit
	}
	if !legal(a.State, StatePublished) {
		return fmt.Errorf("publish requires STAGED, attempt is %s", a.State)
	}
	for _, h := range m.Entries {
		if err := s.VerifyObject(h); err != nil {
			return fmt.Errorf("entry %s unverifiable, publication refused: %w", h, err)
		}
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.now().Format(time.RFC3339Nano)
	if _, err := tx.Exec(`INSERT INTO manifests(manifest_id,snapshot_id,checkpoint,created_at) VALUES(?,?,?,?)`,
		m.ID, m.SnapshotID, m.Checkpoint, now); err != nil {
		return err
	}
	for i, h := range m.Entries {
		if _, err := tx.Exec(`INSERT INTO manifest_entries(manifest_id,hash,position) VALUES(?,?,?)`, m.ID, h, i); err != nil {
			return err
		}
	}
	for _, p := range m.Parents {
		if _, err := tx.Exec(`INSERT INTO edges(parent_id,child_id,kind) VALUES(?,?,?) ON CONFLICT(parent_id,child_id,kind) DO NOTHING`,
			p, m.SnapshotID, "parent"); err != nil {
			return err
		}
	}
	if a.ParentJob != "" {
		if _, err := tx.Exec(`INSERT INTO checkpoints(job_id,cursor,manifest_id,epoch,updated_at) VALUES(?,?,?,?,?)
			ON CONFLICT(job_id) DO UPDATE SET cursor=excluded.cursor, manifest_id=excluded.manifest_id,
			epoch=excluded.epoch, updated_at=excluded.updated_at`,
			a.ParentJob, m.Checkpoint, m.ID, epoch, now); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE attempts SET state=?, manifest_id=?, checkpoint_after=?, updated_at=? WHERE attempt_id=?`,
		StatePublished, m.ID, m.Checkpoint, now, attemptID); err != nil {
		return err
	}
	return tx.Commit()
}

// --- Snapshot pins (readers pin atomically before first file access) ---

func (s *Store) PinSnapshot(snapshotID, owner string) error {
	_, err := s.DB.Exec(`INSERT INTO pins(snapshot_id,owner,acquired_at) VALUES(?,?,?)`,
		snapshotID, owner, s.now().Format(time.RFC3339Nano))
	return err
}

func (s *Store) ReleasePin(snapshotID, owner string) error {
	_, err := s.DB.Exec(`DELETE FROM pins WHERE snapshot_id=? AND owner=?`, snapshotID, owner)
	return err
}

func (s *Store) ActivePins(snapshotID string) ([]string, error) {
	rows, err := s.DB.Query(`SELECT owner FROM pins WHERE snapshot_id=? ORDER BY owner`, snapshotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var o string
		if err := rows.Scan(&o); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// --- Catalog reads for the A2 operations ---

// ObjectRow is the catalog object view returned to the app port.
type ObjectRow = app.ObjectInfo

func (s *Store) ListObjects() ([]ObjectRow, error) {
	rows, err := s.DB.Query(`SELECT hash,nbytes FROM objects ORDER BY hash`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ObjectRow
	for rows.Next() {
		var o ObjectRow
		if err := rows.Scan(&o.Hash, &o.Bytes); err != nil {
			return nil, err
		}
		o.Kind = "raw"
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) GetObject(hash string) (ObjectRow, bool, error) {
	var o ObjectRow
	err := s.DB.QueryRow(`SELECT hash,nbytes FROM objects WHERE hash=?`, hash).Scan(&o.Hash, &o.Bytes)
	if err == sql.ErrNoRows {
		return o, false, nil
	}
	if err != nil {
		return o, false, err
	}
	o.Kind = "raw"
	return o, true, nil
}

// StorageBytes returns logical bytes (distinct CAS objects). WHY distinct:
// identical content stored once must not double-count physical/reserved bytes.
func (s *Store) StorageBytes() (logical int64, objects int, err error) {
	err = s.DB.QueryRow(`SELECT COALESCE(SUM(nbytes),0), COUNT(*) FROM objects`).Scan(&logical, &objects)
	return logical, objects, err
}

func (s *Store) ParentsOf(child string) ([]string, error) {
	return s.edgeQuery(`SELECT parent_id FROM edges WHERE child_id=? ORDER BY parent_id`, child)
}

func (s *Store) ChildrenOf(parent string) ([]string, error) {
	return s.edgeQuery(`SELECT child_id FROM edges WHERE parent_id=? ORDER BY child_id`, parent)
}

func (s *Store) edgeQuery(q, arg string) ([]string, error) {
	rows, err := s.DB.Query(q, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
