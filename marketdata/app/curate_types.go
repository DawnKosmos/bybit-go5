package app

import (
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// A6 persisted plan/recipe types (03 F9/F12, 09 recipe structure v1).
// WHY hash-bound like A4/A5 plans: start/run revalidate the exact
// preview the actor saw; a changed hash is STALE_PLAN, never a silent
// re-plan.

type CuratePlan struct {
	ID              string         `json:"planId"`
	ActorID         string         `json:"actorId"`
	SnapshotIDs     []string       `json:"snapshotIds"`
	SeriesIDs       []string       `json:"seriesIds"`
	Range           domain.Range   `json:"range"`
	TimeAxis        string         `json:"timeAxis"`
	FieldIDs        []string       `json:"fieldIds"`
	Recipe          map[string]any `json:"recipe"`
	Parents         []string       `json:"parents"`
	RowsIn          int            `json:"rowsIn"`
	QualityDecision string         `json:"qualityDecision"`
	Fingerprint     string         `json:"fingerprint"`
	PlanHash        string         `json:"planHash"`
}

// RecipePlan is a previewed analysis recipe (recipe_preview).
type RecipePlan struct {
	ID          string         `json:"planId"`
	ActorID     string         `json:"actorId"`
	SnapshotIDs []string       `json:"snapshotIds"`
	Operation   string         `json:"analysisOperation"`
	Parameters  map[string]any `json:"parameters"`
	Hash        string         `json:"recipeHash"`
	PlanHash    string         `json:"planHash"`
}

// Recipe is an immutable saved version (recipe_save/get).
type Recipe struct {
	ID               string         `json:"recipeId"`
	Version          int64          `json:"version"`
	Hash             string         `json:"hash"`
	ActorID          string         `json:"actorId"`
	ParentID         string         `json:"parentRecipeId,omitempty"`
	SnapshotIDs      []string       `json:"snapshotIds"`
	Operation        string         `json:"analysisOperation"`
	Parameters       map[string]any `json:"parameters"`
	ResultArtifactID string         `json:"resultArtifactId,omitempty"`
	ResultHash       string         `json:"resultHash,omitempty"`
}

type CuratePlanStore interface {
	SaveCuratePlan(p CuratePlan) error
	GetCuratePlan(id string) (CuratePlan, bool, error)
}

type RecipeStore interface {
	SaveRecipePlan(p RecipePlan) error
	GetRecipePlan(id string) (RecipePlan, bool, error)
	SaveRecipe(r Recipe) error
	GetRecipe(id string, version int64) (Recipe, bool, error)
	CountRecipes(id string) (int64, error)
	SetRecipeResult(id string, version int64, artifactID, hash string) error
}
