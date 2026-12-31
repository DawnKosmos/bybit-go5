package storage

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// Attempt.State values — the persistent journal state machine of 02 F6.
// Crash between any two states must be recoverable without inventing a
// new observation or re-fetching before journal reconciliation.
const (
	StateReserved     = "RESERVED"
	StateReceiving    = "RECEIVING"
	StateSealed       = "SEALED"
	StateRawCommitted = "RAW_COMMITTED"
	StateStaged       = "STAGED"
	StatePublished    = "PUBLISHED"
	StateQuarantined  = "QUARANTINED"
	StateTombstoned   = "TOMBSTONED"
	StatePurged       = "PURGED"
)

var legalTransitions = map[string][]string{
	StateReserved:     {StateReceiving},
	StateReceiving:    {StateSealed, StateQuarantined},
	StateSealed:       {StateRawCommitted, StateQuarantined},
	StateRawCommitted: {StateStaged, StateQuarantined},
	StateStaged:       {StatePublished, StateQuarantined},
	StatePublished:    {StateTombstoned},
	StateTombstoned:   {StatePurged},
	StateQuarantined:  {},
	StatePurged:       {},
}

func legal(from, to string) bool {
	for _, s := range legalTransitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

type Attempt struct {
	ID              string
	RequestID       string
	ParentJob       string
	State           string
	TempID          string
	Hash            string
	Bytes           int64
	LeaseOwner      string
	LeaseEpoch      int64
	LeaseExpiresAt  time.Time
	CursorBefore    string
	ManifestID      string
	CheckpointAfter string
	Error           string
}

func (s *Store) tempPath(tempID string) string {
	return filepath.Join(s.Root, "tmp", tempID)
}

// BeginAttempt books the attempt (RESERVED) and creates its temp file
// (RECEIVING). Budget booking happens in the caller (A4); the journal row
// is durable before any byte is received.
func (s *Store) BeginAttempt(requestID, parentJob, cursorBefore string) (Attempt, error) {
	id := domain.NewID("att")
	tempID := "recv-" + id
	now := s.now().Format(time.RFC3339Nano)
	_, err := s.DB.Exec(`INSERT INTO attempts(attempt_id,request_id,parent_job,state,temp_id,cursor_before,updated_at)
		VALUES(?,?,?,?,?,?,?)`, id, requestID, parentJob, StateReserved, tempID, cursorBefore, now)
	if err != nil {
		return Attempt{}, err
	}
	if err := writeFileSync(s.tempPath(tempID), nil); err != nil {
		return Attempt{}, err
	}
	if err := s.setState(id, StateReceiving, 0, ""); err != nil {
		return Attempt{}, err
	}
	return Attempt{ID: id, RequestID: requestID, ParentJob: parentJob, State: StateReceiving, TempID: tempID, CursorBefore: cursorBefore}, nil
}

// WriteTemp appends received bytes to the attempt temp file (streaming).
func (s *Store) WriteTemp(attemptID string, b []byte) error {
	a, err := s.GetAttempt(attemptID)
	if err != nil {
		return err
	}
	if a.State != StateReceiving {
		return fmt.Errorf("attempt %s not RECEIVING (state=%s)", attemptID, a.State)
	}
	f, err := os.OpenFile(s.tempPath(a.TempID), os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(b); err != nil {
		return err
	}
	return f.Sync()
}

// Seal fsyncs the temp file and durably journals hash+length (SEALED).
// Crash before Seal never implies completeness (02 F6).
func (s *Store) Seal(attemptID string, epoch int64) (hash string, n int64, err error) {
	a, err := s.GetAttempt(attemptID)
	if err != nil {
		return "", 0, err
	}
	if err := s.checkLease(a, epoch); err != nil {
		return "", 0, err
	}
	f, err := os.Open(s.tempPath(a.TempID))
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	if err := f.Sync(); err != nil {
		return "", 0, err
	}
	h := sha256.New()
	n, err = copyHash(h, f)
	if err != nil {
		return "", 0, err
	}
	hash = hex.EncodeToString(h.Sum(nil))
	_, err = s.DB.Exec(`UPDATE attempts SET hash=?, nbytes=?, updated_at=? WHERE attempt_id=?`,
		hash, n, s.now().Format(time.RFC3339Nano), attemptID)
	if err != nil {
		return "", 0, err
	}
	if err := s.setState(attemptID, StateSealed, epoch, ""); err != nil {
		return "", 0, err
	}
	return hash, n, nil
}

// CommitRaw renames the sealed temp file under its content hash and
// registers the raw object transactionally (RAW_COMMITTED). Idempotent:
// a crash after rename but before the catalog tx is healed by Recover.
func (s *Store) CommitRaw(attemptID string, epoch int64) error {
	a, err := s.GetAttempt(attemptID)
	if err != nil {
		return err
	}
	if err := s.checkLease(a, epoch); err != nil {
		return err
	}
	dst := s.CASPath(a.Hash)
	if _, err := os.Stat(dst); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}
		if err := os.Rename(s.tempPath(a.TempID), dst); err != nil {
			return err
		}
		syncDir(filepath.Dir(dst))
	}
	if err := s.VerifyObject(a.Hash); err != nil {
		if _, qerr := s.DB.Exec(`INSERT INTO quarantine(id,reason,at) VALUES(?,?,?) ON CONFLICT(id) DO NOTHING`,
			a.Hash, err.Error(), s.now().Format(time.RFC3339Nano)); qerr != nil {
			return qerr
		}
		return s.setState(attemptID, StateQuarantined, epoch, err.Error())
	}
	if err := s.registerObject(a.Hash, a.Bytes); err != nil {
		return err
	}
	return s.setState(attemptID, StateRawCommitted, epoch, "")
}

// Stage marks a committed raw object ready to publish (STAGED). Parser
// errors keep the attempt at RAW_COMMITTED with an error note (02 F6):
// no coverage progress is claimed for undecodable bodies.
func (s *Store) Stage(attemptID string, epoch int64, parserErr string) error {
	if parserErr != "" {
		a, err := s.GetAttempt(attemptID)
		if err != nil {
			return err
		}
		if err := s.checkLease(a, epoch); err != nil {
			return err
		}
		_, err = s.DB.Exec(`UPDATE attempts SET error=?, updated_at=? WHERE attempt_id=?`,
			parserErr, s.now().Format(time.RFC3339Nano), attemptID)
		return err
	}
	return s.setState(attemptID, StateStaged, epoch, "")
}

func (s *Store) setState(attemptID, to string, epoch int64, errMsg string) error {
	a, err := s.GetAttempt(attemptID)
	if err != nil {
		return err
	}
	if !legal(a.State, to) {
		return fmt.Errorf("illegal transition %s -> %s", a.State, to)
	}
	if epoch != 0 {
		if err := s.checkLease(a, epoch); err != nil {
			return err
		}
	}
	_, err = s.DB.Exec(`UPDATE attempts SET state=?, error=?, updated_at=? WHERE attempt_id=?`,
		to, errMsg, s.now().Format(time.RFC3339Nano), attemptID)
	return err
}

func (s *Store) checkLease(a Attempt, epoch int64) error {
	if a.LeaseEpoch == 0 {
		return nil // no lease taken yet (single-writer local path)
	}
	if epoch != a.LeaseEpoch {
		return fmt.Errorf("stale writer: epoch %d != current %d (fencing)", epoch, a.LeaseEpoch)
	}
	if !a.LeaseExpiresAt.IsZero() && s.now().After(a.LeaseExpiresAt) {
		return fmt.Errorf("lease expired for attempt %s", a.ID)
	}
	return nil
}

// AcquireLease takes/renews the writer lease and returns the new fencing epoch.
func (s *Store) AcquireLease(attemptID, owner string) (int64, error) {
	a, err := s.GetAttempt(attemptID)
	if err != nil {
		return 0, err
	}
	epoch := a.LeaseEpoch + 1
	expires := s.now().Add(LeaseTTL).Format(time.RFC3339Nano)
	_, err = s.DB.Exec(`UPDATE attempts SET lease_owner=?, lease_epoch=?, lease_expires_at=?, updated_at=? WHERE attempt_id=?`,
		owner, epoch, expires, s.now().Format(time.RFC3339Nano), attemptID)
	return epoch, err
}

// Heartbeat extends a held lease (callers invoke every HeartbeatEvery).
func (s *Store) Heartbeat(attemptID, owner string, epoch int64) error {
	a, err := s.GetAttempt(attemptID)
	if err != nil {
		return err
	}
	if a.LeaseOwner != owner || a.LeaseEpoch != epoch {
		return fmt.Errorf("heartbeat from non-holder")
	}
	expires := s.now().Add(LeaseTTL).Format(time.RFC3339Nano)
	_, err = s.DB.Exec(`UPDATE attempts SET lease_expires_at=? WHERE attempt_id=?`, expires, attemptID)
	return err
}

func (s *Store) GetAttempt(id string) (Attempt, error) {
	var a Attempt
	var exp sql.NullString
	err := s.DB.QueryRow(`SELECT attempt_id,request_id,parent_job,state,temp_id,hash,nbytes,
		lease_owner,lease_epoch,lease_expires_at,cursor_before,manifest_id,checkpoint_after,error
		FROM attempts WHERE attempt_id=?`, id).Scan(
		&a.ID, &a.RequestID, &a.ParentJob, &a.State, &a.TempID, &a.Hash, &a.Bytes,
		&a.LeaseOwner, &a.LeaseEpoch, &exp, &a.CursorBefore, &a.ManifestID, &a.CheckpointAfter, &a.Error)
	if err != nil {
		return Attempt{}, err
	}
	if exp.Valid && exp.String != "" {
		a.LeaseExpiresAt, _ = time.Parse(time.RFC3339Nano, exp.String)
	}
	return a, nil
}

func copyHash(h io.Writer, r io.Reader) (int64, error) {
	return io.Copy(h, r)
}

var _ = strings.TrimSpace
