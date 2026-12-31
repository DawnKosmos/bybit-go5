package storage

// WHY: Recovery/Backup/Restore in eigener Datei (coding-best-practice 300-
// Zeilen-Modularisierung): Journalabgleich vor jedem neuen Abruf (02 F6).

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// --- Recovery (02 F6): reconcile journal before any new network fetch ---

type RecoveryReport struct {
	QuarantinedIncomplete int      `json:"quarantinedIncomplete"`
	ResumedSealed         int      `json:"resumedSealed"`
	CommittedHealed       int      `json:"committedHealed"`
	IsolatedOrphans       int      `json:"isolatedOrphans"`
	MissingObjects        []string `json:"missingObjects,omitempty"`
}

// Recover reconciles every non-terminal attempt and orphan temp file.
// Missing objects lock their coverage (reported, never silently healed).
func (s *Store) Recover() (RecoveryReport, error) {
	var rep RecoveryReport
	rows, err := s.DB.Query(`SELECT attempt_id,state,temp_id,hash FROM attempts
		WHERE state NOT IN ('PUBLISHED','PURGED','QUARANTINED')`)
	if err != nil {
		return rep, err
	}
	type row struct{ id, state, temp, hash string }
	var pending []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.state, &r.temp, &r.hash); err != nil {
			rows.Close()
			return rep, err
		}
		pending = append(pending, r)
	}
	rows.Close()

	knownTemps := map[string]bool{}
	for _, r := range pending {
		knownTemps[r.temp] = true
		switch r.state {
		case StateReceiving, StateReserved:
			// Crash before Seal: never assume completeness. A readable
			// prefix is quarantined as an incomplete fragment.
			_, statErr := os.Stat(s.tempPath(r.temp))
			reason := "incomplete fragment after crash before seal"
			if os.IsNotExist(statErr) {
				reason = "missing evidence: temp file lost before seal"
			}
			if _, err := s.DB.Exec(`UPDATE attempts SET state=?, error=?, updated_at=? WHERE attempt_id=?`,
				StateQuarantined, reason, s.now().Format(time.RFC3339Nano), r.id); err != nil {
				return rep, err
			}
			rep.QuarantinedIncomplete++
		case StateSealed:
			if _, err := os.Stat(s.CASPath(r.hash)); err == nil {
				// Crash after rename, before catalog commit: heal idempotently.
				if err := s.registerObject(r.hash, 0); err == nil {
					var n int64
					_ = s.DB.QueryRow(`SELECT nbytes FROM attempts WHERE attempt_id=?`, r.id).Scan(&n)
					_ = s.registerObject(r.hash, n)
					if _, err := s.DB.Exec(`UPDATE attempts SET state=?, updated_at=? WHERE attempt_id=?`,
						StateRawCommitted, s.now().Format(time.RFC3339Nano), r.id); err == nil {
						rep.CommittedHealed++
					}
				}
			} else {
				rep.ResumedSealed++ // temp still sealable; caller reprocesses same raw page
			}
		case StateRawCommitted, StateStaged:
			if err := s.VerifyObject(r.hash); err != nil {
				rep.MissingObjects = append(rep.MissingObjects, r.hash)
			}
		}
	}
	// Orphan temp files (no journal row) are isolated, never treated as proof.
	entries, err := os.ReadDir(filepath.Join(s.Root, "tmp"))
	if err != nil {
		return rep, err
	}
	for _, e := range entries {
		if knownTemps[e.Name()] {
			continue
		}
		dst := filepath.Join(s.Root, "quarantine", e.Name())
		if err := os.Rename(filepath.Join(s.Root, "tmp", e.Name()), dst); err == nil {
			rep.IsolatedOrphans++
			_, _ = s.DB.Exec(`INSERT INTO quarantine(id,reason,at) VALUES(?,?,?) ON CONFLICT(id) DO NOTHING`,
				e.Name(), "orphan temp file isolated by recovery", s.now().Format(time.RFC3339Nano))
		}
	}
	return rep, nil
}

// --- Backup / Restore (02: consistent copy + pinned hash list) ---

func (s *Store) Backup(destDir string) error {
	if err := os.MkdirAll(destDir, 0o750); err != nil {
		return err
	}
	// Pin the referenced hash set first (single short read), copy after.
	objs, err := s.ListObjects()
	if err != nil {
		return err
	}
	dbCopy := filepath.Join(destDir, "catalog.db")
	if _, err := s.DB.Exec(`VACUUM INTO ?`, dbCopy); err != nil {
		return err
	}
	hashes := map[string]int64{}
	for _, o := range objs {
		hashes[o.Hash] = o.Bytes
		dst := filepath.Join(destDir, "objects", o.Hash[:2], o.Hash)
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}
		if err := copyFile(s.CASPath(o.Hash), dst); err != nil {
			return err
		}
	}
	b, _ := json.MarshalIndent(hashes, "", "  ")
	return os.WriteFile(filepath.Join(destDir, "objects.json"), b, 0o640)
}

// Restore verifies a backup into an EMPTY target and returns object count.
func Restore(srcDir, targetDir string) (int, error) {
	if _, err := os.Stat(filepath.Join(targetDir, "catalog.db")); err == nil {
		return 0, fmt.Errorf("restore target %s is not empty", targetDir)
	}
	st, err := Open(targetDir)
	if err != nil {
		return 0, err
	}
	defer st.Close()
	if err := copyFile(filepath.Join(srcDir, "catalog.db"), filepath.Join(targetDir, "catalog.db")); err != nil {
		return 0, err
	}
	raw, err := os.ReadFile(filepath.Join(srcDir, "objects.json"))
	if err != nil {
		return 0, err
	}
	var hashes map[string]int64
	if err := json.Unmarshal(raw, &hashes); err != nil {
		return 0, err
	}
	// Reopen on the restored catalog so WAL/checks run against it.
	st.DB.Close()
	st2, err := Open(targetDir)
	if err != nil {
		return 0, err
	}
	defer st2.Close()
	for h := range hashes {
		src := filepath.Join(srcDir, "objects", h[:2], h)
		dst := st2.CASPath(h)
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return 0, err
		}
		if err := copyFile(src, dst); err != nil {
			return 0, err
		}
		if err := st2.VerifyObject(h); err != nil {
			return 0, err
		}
	}
	return len(hashes), nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
