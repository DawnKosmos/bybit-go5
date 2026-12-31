package storage

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// Export plans persist preview bindings so export_start revalidates the
// exact hash (03 plan/start pattern, shared with fetch plans).

func (s *Store) SaveExportPlan(p app.ExportPlan) error {
	if _, err := s.DB.Exec(`CREATE TABLE IF NOT EXISTS export_plans(
		plan_id TEXT PRIMARY KEY, payload TEXT NOT NULL, created_at TEXT NOT NULL)`); err != nil {
		return err
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO export_plans(plan_id,payload,created_at) VALUES(?,?,?)
		ON CONFLICT(plan_id) DO NOTHING`, p.ID, string(b), s.now().Format(time.RFC3339Nano))
	return err
}

func (s *Store) GetExportPlan(id string) (app.ExportPlan, bool, error) {
	var payload string
	// Table may not exist on a fresh catalog before first Save.
	err := s.DB.QueryRow(`SELECT payload FROM export_plans WHERE plan_id=?`, id).Scan(&payload)
	if err == sql.ErrNoRows {
		return app.ExportPlan{}, false, nil
	}
	if err != nil {
		return app.ExportPlan{}, false, err
	}
	var p app.ExportPlan
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return app.ExportPlan{}, false, err
	}
	return p, true, nil
}
