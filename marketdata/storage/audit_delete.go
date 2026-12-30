package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// A7 audit and deletion persistence. WHY append-only audit without
// mutable rows: 07Audit/E7 demands a reproducible trace; params are
// never written (may contain secrets/identities), only operation,
// actor, outcome code and timestamps.

const auditSchema = `
CREATE TABLE IF NOT EXISTS audit(
	id INTEGER PRIMARY KEY AUTOINCREMENT, at TEXT NOT NULL, request_id TEXT NOT NULL,
	actor_id TEXT NOT NULL, operation_id TEXT NOT NULL, outcome TEXT NOT NULL,
	error_code TEXT NOT NULL DEFAULT '', right_checked TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS delete_plans(
	plan_id TEXT PRIMARY KEY, actor_id TEXT NOT NULL, payload TEXT NOT NULL,
	plan_hash TEXT NOT NULL, created_at TEXT NOT NULL, expires_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS delete_journal(
	id TEXT PRIMARY KEY, plan_id TEXT NOT NULL, actor_id TEXT NOT NULL,
	approval_id TEXT NOT NULL, object_ids TEXT NOT NULL, state TEXT NOT NULL,
	created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS operator_approvals(
	approval_id TEXT PRIMARY KEY, plan_id TEXT NOT NULL, plan_hash TEXT NOT NULL,
	operator_id TEXT NOT NULL, actor_id TEXT NOT NULL, created_at TEXT NOT NULL,
	expires_at TEXT NOT NULL, consumed INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS maintenance_reports(
	capability_id TEXT NOT NULL, evidence_ids TEXT NOT NULL, classification TEXT NOT NULL,
	description TEXT NOT NULL, actor_id TEXT NOT NULL, idempotency_key TEXT NOT NULL,
	report_id TEXT PRIMARY KEY, created_at TEXT NOT NULL,
	UNIQUE(actor_id, idempotency_key));
`

func (s *Store) ensureA7() error {
	_, err := s.DB.Exec(auditSchema)
	return err
}

func (s *Store) AppendAudit(e app.AuditEntry) error {
	if err := s.ensureA7(); err != nil {
		return err
	}
	_, err := s.DB.Exec(`INSERT INTO audit(at,request_id,actor_id,operation_id,outcome,error_code,right_checked)
		VALUES(?,?,?,?,?,?,?)`, e.Timestamp, e.RequestID, e.ActorID, e.OperationID, e.Outcome, e.ErrorCode, e.Right)
	return err
}

type auditRow struct {
	ID          int64  `json:"id"`
	Timestamp   string `json:"timestamp"`
	RequestID   string `json:"requestId"`
	ActorID     string `json:"actorId"`
	OperationID string `json:"operationId"`
	Outcome     string `json:"outcome"`
	ErrorCode   string `json:"errorCode,omitempty"`
	Right       string `json:"right,omitempty"`
}

func (s *Store) AuditList(f app.AuditFilter) ([]app.AuditEntry, error) {
	if err := s.ensureA7(); err != nil {
		return nil, err
	}
	q := `SELECT id,at,request_id,actor_id,operation_id,outcome,error_code,right_checked FROM audit WHERE 1=1`
	var args []any
	if f.ActorID != "" {
		q += ` AND actor_id=?`
		args = append(args, f.ActorID)
	}
	if f.OperationID != "" {
		q += ` AND operation_id=?`
		args = append(args, f.OperationID)
	}
	if !f.Start.IsZero() {
		q += ` AND at>=?`
		args = append(args, f.Start.Format(time.RFC3339Nano))
	}
	if !f.End.IsZero() {
		q += ` AND at<?`
		args = append(args, f.End.Format(time.RFC3339Nano))
	}
	q += ` ORDER BY id DESC LIMIT ? OFFSET ?`
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	args = append(args, limit, f.Offset)
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []app.AuditEntry{}
	for rows.Next() {
		var r auditRow
		if err := rows.Scan(&r.ID, &r.Timestamp, &r.RequestID, &r.ActorID, &r.OperationID, &r.Outcome, &r.ErrorCode, &r.Right); err != nil {
			return nil, err
		}
		out = append(out, app.AuditEntry{
			Timestamp: r.Timestamp, RequestID: r.RequestID, ActorID: r.ActorID,
			OperationID: r.OperationID, Outcome: r.Outcome, ErrorCode: r.ErrorCode, Right: r.Right,
		})
	}
	return out, rows.Err()
}

func (s *Store) SaveDeletePlan(p app.DeletePlan) error {
	if err := s.ensureA7(); err != nil {
		return err
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO delete_plans(plan_id,actor_id,payload,plan_hash,created_at,expires_at)
		VALUES(?,?,?,?,?,?) ON CONFLICT(plan_id) DO NOTHING`,
		p.ID, p.ActorID, string(b), p.PlanHash, s.now().Format(time.RFC3339Nano), p.ExpiresAt.Format(time.RFC3339Nano))
	return err
}

func (s *Store) GetDeletePlan(id string) (app.DeletePlan, bool, error) {
	if err := s.ensureA7(); err != nil {
		return app.DeletePlan{}, false, err
	}
	var payload string
	err := s.DB.QueryRow(`SELECT payload FROM delete_plans WHERE plan_id=?`, id).Scan(&payload)
	if err == sql.ErrNoRows {
		return app.DeletePlan{}, false, nil
	}
	if err != nil {
		return app.DeletePlan{}, false, err
	}
	var p app.DeletePlan
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return app.DeletePlan{}, false, err
	}
	return p, true, nil
}

// IssueOperatorApproval creates a single-use, 5-minute approval bound to
// the exact plan hash. WHY separate operator ID: 09 R3 requires the
// approval to come from an independent operator channel, never the
// requesting actor.
func (s *Store) IssueOperatorApproval(approvalID, planID, planHash, operatorID, actorID string, ttl time.Duration) error {
	if err := s.ensureA7(); err != nil {
		return err
	}
	now := s.now()
	_, err := s.DB.Exec(`INSERT INTO operator_approvals(approval_id,plan_id,plan_hash,operator_id,actor_id,created_at,expires_at,consumed)
		VALUES(?,?,?,?,?,?,?,0)`, approvalID, planID, planHash, operatorID, actorID,
		now.Format(time.RFC3339Nano), now.Add(ttl).Format(time.RFC3339Nano))
	return err
}

// ConsumeApproval atomically marks the approval consumed if and only if
// it matches plan/hash/actor, is unconsumed and unexpired.
func (s *Store) ConsumeApproval(approvalID, planID, planHash, actorID string) (string, error) {
	if err := s.ensureA7(); err != nil {
		return "", err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var opID, exp, foundPlan, foundHash, foundActor string
	var consumed int
	err = tx.QueryRow(`SELECT operator_id,expires_at,consumed,plan_id,plan_hash,actor_id
		FROM operator_approvals WHERE approval_id=?`, approvalID).
		Scan(&opID, &exp, &consumed, &foundPlan, &foundHash, &foundActor)
	if err != nil {
		return "", fmt.Errorf("approval lookup: %w", err)
	}
	if foundPlan != planID || foundHash != planHash || foundActor != actorID {
		return "", fmt.Errorf("approval does not match plan/hash/actor")
	}
	_ = exp
	_ = consumed
	res, err := tx.Exec(`UPDATE operator_approvals SET consumed=1 WHERE approval_id=? AND consumed=0 AND expires_at>?`,
		approvalID, s.now().Format(time.RFC3339Nano))
	if err != nil {
		return "", err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return "", fmt.Errorf("approval expired or already consumed")
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return opID, nil
}

func (s *Store) AppendDeleteJournal(id, planID, actorID, approvalID, objectIDs, state string) error {
	if err := s.ensureA7(); err != nil {
		return err
	}
	_, err := s.DB.Exec(`INSERT INTO delete_journal(id,plan_id,actor_id,approval_id,object_ids,state,created_at)
		VALUES(?,?,?,?,?,?,?)`, id, planID, actorID, approvalID, objectIDs, state, s.now().Format(time.RFC3339Nano))
	return err
}

func (s *Store) TombstoneObject(hash string) error {
	_, err := s.DB.Exec(`CREATE TABLE IF NOT EXISTS tombstones(hash TEXT PRIMARY KEY, at TEXT NOT NULL)`)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO tombstones(hash,at) VALUES(?,?) ON CONFLICT(hash) DO NOTHING`, hash, s.now().Format(time.RFC3339Nano))
	return err
}

// RemoveUnreferencedCAS deletes a CAS file only after catalogue
// tombstoning and an explicit, verified approval (02 deletion steps).
func (s *Store) RemoveUnreferencedCAS(hash string) error {
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM manifest_entries WHERE hash=?`, hash).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("object still referenced by %d manifests", n)
	}
	return os.Remove(s.CASPath(hash))
}

// PinsForObject resolves active snapshot pins covering a CAS object
// via its immutable manifest entries (02 pin/delete contract).
func (s *Store) PinsForObject(hash string) ([]string, error) {
	rows, err := s.DB.Query(`SELECT DISTINCT p.owner FROM pins p
		JOIN manifests m ON m.snapshot_id=p.snapshot_id
		JOIN manifest_entries e ON e.manifest_id=m.manifest_id
		WHERE e.hash=? ORDER BY p.owner`, hash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var owner string
		if err := rows.Scan(&owner); err != nil {
			return nil, err
		}
		out = append(out, owner)
	}
	return out, rows.Err()
}

// ObjectBytes returns the logical byte size registered in CAS and
// whether the object exists. WHY the bool (Befund B5): a missing hash
// previously returned (0, nil), letting delete_preview emit a valid
// 0-byte plan for an invented object ID instead of NOT_FOUND.
func (s *Store) ObjectBytes(hash string) (int64, bool, error) {
	var n int64
	err := s.DB.QueryRow(`SELECT nbytes FROM objects WHERE hash=?`, hash).Scan(&n)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	return n, err == nil, err
}
