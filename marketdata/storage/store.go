package storage

// WHY: SQLite ist die einzige Katalogwahrheit (01-architektur.md); Rohobjekte
// liegen unveraenderlich unter Inhaltsadresse. Ein Writer, WAL, Fremdschluessel
// an, kurze serialisierte Schreibtransaktionen (02-daten.md "Speicher").

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// LeaseContract is fixed by 02 F6: 60s lease, 15s heartbeat cadence.
const (
	LeaseTTL       = 60 * time.Second
	HeartbeatEvery = 15 * time.Second
)

type Store struct {
	Root string // catalog root: catalog.db + objects/ + tmp/ + quarantine/
	DB   *sql.DB
	Now  func() time.Time // injectable for lease/crash tests
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now().UTC()
}

// Open creates/opens the catalog under root and applies migrations.
func Open(root string) (*Store, error) {
	for _, d := range []string{root, filepath.Join(root, "objects"), filepath.Join(root, "tmp"), filepath.Join(root, "quarantine")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return nil, err
		}
	}
	dsn := filepath.Join(root, "catalog.db") +
		"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // WHY: ein Writer pro Katalog (02 F6); Leser serialisieren kurz.
	s := &Store{Root: root, DB: db, Now: func() time.Time { return time.Now().UTC() }}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

const schemaV1 = `
CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS objects(
	hash TEXT PRIMARY KEY, nbytes INTEGER NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS attempts(
	attempt_id TEXT PRIMARY KEY, request_id TEXT NOT NULL, parent_job TEXT NOT NULL DEFAULT '',
	state TEXT NOT NULL, temp_id TEXT NOT NULL DEFAULT '', hash TEXT NOT NULL DEFAULT '',
	nbytes INTEGER NOT NULL DEFAULT 0, lease_owner TEXT NOT NULL DEFAULT '',
	lease_epoch INTEGER NOT NULL DEFAULT 0, lease_expires_at TEXT NOT NULL DEFAULT '',
	cursor_before TEXT NOT NULL DEFAULT '', manifest_id TEXT NOT NULL DEFAULT '',
	checkpoint_after TEXT NOT NULL DEFAULT '', error TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS manifests(
	manifest_id TEXT PRIMARY KEY, snapshot_id TEXT NOT NULL, checkpoint TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS manifest_entries(
	manifest_id TEXT NOT NULL REFERENCES manifests(manifest_id),
	hash TEXT NOT NULL REFERENCES objects(hash), position INTEGER NOT NULL,
	PRIMARY KEY(manifest_id, position));
CREATE TABLE IF NOT EXISTS edges(
	parent_id TEXT NOT NULL, child_id TEXT NOT NULL, kind TEXT NOT NULL,
	PRIMARY KEY(parent_id, child_id, kind));
CREATE TABLE IF NOT EXISTS checkpoints(
	job_id TEXT PRIMARY KEY, cursor TEXT NOT NULL DEFAULT '', manifest_id TEXT NOT NULL DEFAULT '',
	epoch INTEGER NOT NULL DEFAULT 0, updated_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS pins(
	snapshot_id TEXT NOT NULL, owner TEXT NOT NULL, acquired_at TEXT NOT NULL,
	PRIMARY KEY(snapshot_id, owner));
CREATE TABLE IF NOT EXISTS quarantine(
	id TEXT PRIMARY KEY, reason TEXT NOT NULL, at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS plans(
	plan_id TEXT PRIMARY KEY, actor_id TEXT NOT NULL, payload TEXT NOT NULL,
	plan_hash TEXT NOT NULL, expires_at TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS jobs(
	job_id TEXT PRIMARY KEY, actor_id TEXT NOT NULL, kind TEXT NOT NULL, state TEXT NOT NULL,
	version INTEGER NOT NULL DEFAULT 1, plan_id TEXT NOT NULL DEFAULT '', payload TEXT NOT NULL DEFAULT '{}',
	budget_requests INTEGER NOT NULL DEFAULT 0, budget_bytes INTEGER NOT NULL DEFAULT 0,
	used_requests INTEGER NOT NULL DEFAULT 0, used_bytes INTEGER NOT NULL DEFAULT 0,
	retries INTEGER NOT NULL DEFAULT 0, checkpoint TEXT NOT NULL DEFAULT '',
	error TEXT NOT NULL DEFAULT '', provider_id TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS idempotency(
	actor_id TEXT NOT NULL, operation TEXT NOT NULL, idem_key TEXT NOT NULL,
	payload_hash TEXT NOT NULL, job_id TEXT NOT NULL, created_at TEXT NOT NULL,
	PRIMARY KEY(actor_id, operation, idem_key));
CREATE TABLE IF NOT EXISTS reservations(
	series_id TEXT NOT NULL, utc_day TEXT NOT NULL, job_id TEXT NOT NULL,
	PRIMARY KEY(series_id, utc_day));
CREATE TABLE IF NOT EXISTS instruments(
	series_id TEXT PRIMARY KEY, symbol TEXT NOT NULL, listing_start_ms INTEGER NOT NULL,
	provider_id TEXT NOT NULL DEFAULT '', capability_id TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS bar_objects(
	hash TEXT PRIMARY KEY, series_id TEXT NOT NULL, start_ms INTEGER NOT NULL, end_ms INTEGER NOT NULL);
`

func (s *Store) migrate() error {
	if _, err := s.DB.Exec(schemaV1); err != nil {
		return fmt.Errorf("migrate v1: %w", err)
	}
	// WHY additive Spalten-Migration (Provider-Plan §4.5): Bestands-DBs
	// erhalten provider_id/capability_id mit Default ''. Leere Bindung
	// bedeutet "Altbestand ohne registrierte Bindung" — der Planner
	// fällt dafür auf die dokumentierte Legacy-Bybit-Bindung zurück,
	// neue Discovery-Daten tragen ihre Bindung ab dem ersten Registrieren.
	if err := s.addColumnIfMissing("instruments", "provider_id", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return fmt.Errorf("migrate instruments.provider_id: %w", err)
	}
	if err := s.addColumnIfMissing("instruments", "capability_id", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return fmt.Errorf("migrate instruments.capability_id: %w", err)
	}
	var v string
	err := s.DB.QueryRow(`SELECT value FROM meta WHERE key='schema_version'`).Scan(&v)
	if err == sql.ErrNoRows {
		_, err = s.DB.Exec(`INSERT INTO meta(key,value) VALUES('schema_version','1')`)
	}
	return err
}

// addColumnIfMissing ergänzt eine Spalte idempotent (PRAGMA table_info
// statt Fehler-Vermutung). WHY: Schema-Fortschreibung ohne Versions-
// Tabelle-Umbau; Wiederholbarkeit ist die Sicherheitseigenschaft.
func (s *Store) addColumnIfMissing(table, column, decl string) error {
	rows, err := s.DB.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = s.DB.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, table, column, decl))
	return err
}

func (s *Store) SchemaVersion() (string, error) {
	var v string
	err := s.DB.QueryRow(`SELECT value FROM meta WHERE key='schema_version'`).Scan(&v)
	return v, err
}

// CASPath maps a content hash to its immutable object file.
func (s *Store) CASPath(hash string) string {
	if len(hash) < 3 {
		return filepath.Join(s.Root, "objects", hash)
	}
	return filepath.Join(s.Root, "objects", hash[:2], hash)
}

func HashBytes(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// PutBytes stores b content-addressed (temp on same volume -> fsync ->
// atomic rename -> dir fsync) and registers it idempotently.
func (s *Store) PutBytes(b []byte) (string, error) {
	hash := HashBytes(b)
	dst := s.CASPath(hash)
	if _, err := os.Stat(dst); err == nil {
		if err := s.registerObject(hash, int64(len(b))); err != nil {
			return "", err
		}
		return hash, nil
	}
	tmp := filepath.Join(s.Root, "tmp", "put-"+hash)
	if err := writeFileSync(tmp, b); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return "", err
	}
	syncDir(filepath.Dir(dst))
	if err := s.registerObject(hash, int64(len(b))); err != nil {
		return "", err
	}
	return hash, nil
}

func (s *Store) registerObject(hash string, n int64) error {
	_, err := s.DB.Exec(`INSERT INTO objects(hash,nbytes,created_at) VALUES(?,?,?)
		ON CONFLICT(hash) DO NOTHING`, hash, n, s.now().Format(time.RFC3339Nano))
	return err
}

// VerifyObject re-hashes the CAS file; a mismatch is corruption (E7 path).
func (s *Store) VerifyObject(hash string) error {
	f, err := os.Open(s.CASPath(hash))
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := copyHash(h, f); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != hash {
		return fmt.Errorf("object %s corrupt: content hash %s", hash, got)
	}
	return nil
}

func writeFileSync(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
}
