package storage

import (
	"encoding/json"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// Maintenance report persistence (A7), split for the 300-line limit.

func (s *Store) SaveMaintenanceReport(r app.MaintenanceReport) error {
	if err := s.ensureA7(); err != nil {
		return err
	}
	_, err := s.DB.Exec(`INSERT INTO maintenance_reports(capability_id,evidence_ids,classification,description,actor_id,idempotency_key,report_id,created_at)
		VALUES(?,?,?,?,?,?,?,?)`, r.CapabilityID, joinCSV(r.EvidenceIDs), r.Classification, r.Description,
		r.ActorID, r.IdempotencyKey, r.ID, s.now().Format(time.RFC3339Nano))
	return err
}

func (s *Store) MaintenanceReports(capabilityID string) ([]app.MaintenanceReport, error) {
	if err := s.ensureA7(); err != nil {
		return nil, err
	}
	q := `SELECT capability_id,evidence_ids,classification,description,actor_id,idempotency_key,report_id,created_at FROM maintenance_reports`
	var args []any
	if capabilityID != "" {
		q += ` WHERE capability_id=?`
		args = append(args, capabilityID)
	}
	q += ` ORDER BY created_at DESC LIMIT 100`
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []app.MaintenanceReport{}
	for rows.Next() {
		var r app.MaintenanceReport
		var ev string
		if err := rows.Scan(&r.CapabilityID, &ev, &r.Classification, &r.Description, &r.ActorID, &r.IdempotencyKey, &r.ID, &r.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(ev), &r.EvidenceIDs)
		out = append(out, r)
	}
	return out, rows.Err()
}

func joinCSV(xs []string) string {
	b, _ := json.Marshal(xs)
	return string(b)
}
