package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// A6 persistence: curate plans, recipe plans, immutable recipes — same
// JSON-payload pattern as export_plans (A5) so start/run revalidate the
// exact previewed hash (03 plan/start contract).

func (s *Store) ensureTable(name, ddl string) error {
	_, err := s.DB.Exec(ddl)
	return err
}

func (s *Store) SaveCuratePlan(p app.CuratePlan) error {
	if err := s.ensureTable("curate_plans", `CREATE TABLE IF NOT EXISTS curate_plans(
		plan_id TEXT PRIMARY KEY, payload TEXT NOT NULL, created_at TEXT NOT NULL)`); err != nil {
		return err
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO curate_plans(plan_id,payload,created_at) VALUES(?,?,?)
		ON CONFLICT(plan_id) DO NOTHING`, p.ID, string(b), s.now().Format(time.RFC3339Nano))
	return err
}

func (s *Store) GetCuratePlan(id string) (app.CuratePlan, bool, error) {
	if err := s.ensureTable("x", `CREATE TABLE IF NOT EXISTS curate_plans(
		plan_id TEXT PRIMARY KEY, payload TEXT NOT NULL, created_at TEXT NOT NULL)`); err != nil {
		return app.CuratePlan{}, false, err
	}
	var payload string
	err := s.DB.QueryRow(`SELECT payload FROM curate_plans WHERE plan_id=?`, id).Scan(&payload)
	if err == sql.ErrNoRows {
		return app.CuratePlan{}, false, nil
	}
	if err != nil {
		return app.CuratePlan{}, false, err
	}
	var p app.CuratePlan
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return app.CuratePlan{}, false, err
	}
	return p, true, nil
}

func (s *Store) SaveRecipePlan(p app.RecipePlan) error {
	if err := s.ensureTable("recipe_plans", `CREATE TABLE IF NOT EXISTS recipe_plans(
		plan_id TEXT PRIMARY KEY, payload TEXT NOT NULL, created_at TEXT NOT NULL)`); err != nil {
		return err
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO recipe_plans(plan_id,payload,created_at) VALUES(?,?,?)
		ON CONFLICT(plan_id) DO NOTHING`, p.ID, string(b), s.now().Format(time.RFC3339Nano))
	return err
}

func (s *Store) GetRecipePlan(id string) (app.RecipePlan, bool, error) {
	if err := s.ensureTable("x", `CREATE TABLE IF NOT EXISTS recipe_plans(
		plan_id TEXT PRIMARY KEY, payload TEXT NOT NULL, created_at TEXT NOT NULL)`); err != nil {
		return app.RecipePlan{}, false, err
	}
	var payload string
	err := s.DB.QueryRow(`SELECT payload FROM recipe_plans WHERE plan_id=?`, id).Scan(&payload)
	if err == sql.ErrNoRows {
		return app.RecipePlan{}, false, nil
	}
	if err != nil {
		return app.RecipePlan{}, false, err
	}
	var p app.RecipePlan
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return app.RecipePlan{}, false, err
	}
	return p, true, nil
}

func (s *Store) SaveRecipe(r app.Recipe) error {
	if err := s.ensureTable("recipes", `CREATE TABLE IF NOT EXISTS recipes(
		recipe_id TEXT NOT NULL, version INTEGER NOT NULL, payload TEXT NOT NULL,
		created_at TEXT NOT NULL, PRIMARY KEY(recipe_id, version))`); err != nil {
		return err
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO recipes(recipe_id,version,payload,created_at) VALUES(?,?,?,?)`,
		r.ID, r.Version, string(b), s.now().Format(time.RFC3339Nano))
	return err
}

func (s *Store) GetRecipe(id string, version int64) (app.Recipe, bool, error) {
	if err := s.ensureTable("x", `CREATE TABLE IF NOT EXISTS recipes(
		recipe_id TEXT NOT NULL, version INTEGER NOT NULL, payload TEXT NOT NULL,
		created_at TEXT NOT NULL, PRIMARY KEY(recipe_id, version))`); err != nil {
		return app.Recipe{}, false, err
	}
	var payload string
	err := s.DB.QueryRow(`SELECT payload FROM recipes WHERE recipe_id=? AND version=?`, id, version).Scan(&payload)
	if err == sql.ErrNoRows {
		return app.Recipe{}, false, nil
	}
	if err != nil {
		return app.Recipe{}, false, err
	}
	var r app.Recipe
	if err := json.Unmarshal([]byte(payload), &r); err != nil {
		return app.Recipe{}, false, err
	}
	return r, true, nil
}

func (s *Store) CountRecipes(id string) (int64, error) {
	if err := s.ensureTable("x", `CREATE TABLE IF NOT EXISTS recipes(
		recipe_id TEXT NOT NULL, version INTEGER NOT NULL, payload TEXT NOT NULL,
		created_at TEXT NOT NULL, PRIMARY KEY(recipe_id, version))`); err != nil {
		return 0, err
	}
	var n int64
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM recipes WHERE recipe_id=?`, id).Scan(&n)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return n, err
}

func (s *Store) SetRecipeResult(id string, version int64, artifactID, hash string) error {
	r, found, err := s.GetRecipe(id, version)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("recipe not found: %s v%d", id, version)
	}
	r.ResultArtifactID = artifactID
	r.ResultHash = hash
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`UPDATE recipes SET payload=? WHERE recipe_id=? AND version=?`,
		string(b), id, version)
	return err
}

// GetBytes reads a CAS object by content hash (ArtifactStore, A6).
func (s *Store) GetBytes(hash string) ([]byte, error) {
	return os.ReadFile(s.CASPath(hash))
}
