package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/DawnKosmos/bybit-go5/marketdata/compute"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

type recipePreviewResult struct {
	PlanID     string `json:"planId"`
	PlanHash   string `json:"planHash"`
	RecipeHash string `json:"recipeHash"`
	Operation  string `json:"analysisOperation"`
}

type recipeSaveResult struct {
	RecipeID string `json:"recipeId"`
	Version  int64  `json:"version"`
	Hash     string `json:"hash"`
}

func canonicalJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func recipesReady(s *Service, op string) *domain.AppError {
	if s.Recipes == nil {
		return domain.Unavailable(op + " (no recipe store configured)")
	}
	return nil
}

// validateRecipeParameters checks the bound analysis parameters per
// operation (03 F9): registered metrics, raster, indicator schema.
// No free code ever runs from parameters.
func validateRecipeParameters(op string, p map[string]any) *domain.AppError {
	bad := func(field, msg string) *domain.AppError { return domain.InvalidInput(field, msg) }
	switch op {
	case "quality", "profile", "compare":
		ids := paramStringList(p, "metricIds")
		if len(ids) == 0 {
			return bad("parameters.metricIds", "required")
		}
		for _, id := range ids {
			if _, ok := compute.Metrics[id]; !ok && id != metricReturnsCorrelation {
				return bad("parameters.metricIds", "unknown metric id: "+id)
			}
			if id == metricReturnsCorrelation && op != "compare" {
				return bad("parameters.metricIds", "returns-correlation only in compare")
			}
		}
		sids := paramStringList(p, "seriesIds")
		if op == "compare" && len(sids) != 2 {
			return bad("parameters.seriesIds", "exactly two required")
		}
		if op != "compare" && (len(sids) == 0 || len(sids) > 20) {
			return bad("parameters.seriesIds", "1-20 required")
		}
	case "chart":
		if _, err := compute.ParseRaster(paramString(p, "raster")); err != nil {
			return bad("parameters.raster", err.Error())
		}
	case "indicator":
		if paramString(p, "indicatorId") != compute.SMAID {
			return bad("parameters.indicatorId", "unsupported indicator (v1: sma)")
		}
		if paramInt(p, "indicatorVersion") != compute.SMAVersion {
			return bad("parameters.indicatorVersion", "unsupported version (v1: 1)")
		}
		if pr, ok := p["parameters"].(map[string]any); ok {
			if v, ok2 := pr["period"]; ok2 {
				f, ok3 := v.(float64)
				if !ok3 || int64(f) < compute.SMAMin || int64(f) > compute.SMAMax {
					return bad("parameters.parameters.period", fmt.Sprintf("range [%d,%d]", compute.SMAMin, compute.SMAMax))
				}
			}
		}
		if _, err := compute.ParseRaster(paramString(p, "raster")); err != nil {
			return bad("parameters.raster", err.Error())
		}
	}
	return nil
}

func (s *Service) handleRecipePreview(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := recipesReady(s, "recipe_preview"); err != nil {
		return nil, err
	}
	if err := s.snapshotReady("recipe_preview"); err != nil {
		return nil, err
	}
	snapshots := paramStringList(params, "snapshotIds")
	if len(snapshots) == 0 {
		return nil, domain.InvalidInput("snapshotIds", "required")
	}
	for _, snap := range snapshots {
		if !s.Snapshot.SnapshotExists(snap) {
			return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "snapshot not found: " + snap}
		}
	}
	op := paramString(params, "analysisOperation")
	parameters, _ := params["parameters"].(map[string]any)
	if parameters == nil {
		return nil, domain.InvalidInput("parameters", "object required")
	}
	if aerr := validateRecipeParameters(op, parameters); aerr != nil {
		return nil, aerr
	}
	// Bind exactly one snapshot into the parameters (03 snapshot-bound).
	bound := map[string]any{}
	for k, v := range parameters {
		bound[k] = v
	}
	if paramString(bound, "snapshotId") == "" {
		bound["snapshotId"] = snapshots[0]
	}
	hash := PayloadHash("recipe", op, strings.Join(snapshots, ","), canonicalJSON(bound))
	plan := RecipePlan{
		ID: domain.NewID("rplan"), ActorID: actor.ID, SnapshotIDs: snapshots,
		Operation: op, Parameters: bound, Hash: hash,
	}
	plan.PlanHash = PayloadHash("recipe_preview", plan.ID, hash)
	if err := s.Recipes.SaveRecipePlan(plan); err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	return recipePreviewResult{PlanID: plan.ID, PlanHash: plan.PlanHash, RecipeHash: hash, Operation: op}, nil
}

func (s *Service) handleRecipeSave(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := recipesReady(s, "recipe_save"); err != nil {
		return nil, err
	}
	planID := paramString(params, "planId")
	planHash := paramString(params, "planHash")
	plan, found, err := s.Recipes.GetRecipePlan(planID)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	if !found {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "recipe plan not found: " + planID}
	}
	if plan.ActorID != actor.ID {
		return nil, domain.Forbidden("recipe plan belongs to another actor")
	}
	if plan.PlanHash != planHash {
		return nil, &domain.AppError{Code: domain.ErrStalePlan, Message: "recipe plan hash mismatch"}
	}
	parentID := paramString(params, "parentRecipeId")
	if parentID != "" {
		n, err := s.Recipes.CountRecipes(parentID)
		if err != nil || n == 0 {
			return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "parent recipe not found: " + parentID}
		}
	}
	id := "rcp_" + plan.Hash
	if len(plan.Hash) > 16 {
		id = "rcp_" + plan.Hash[:16]
	}
	count, err := s.Recipes.CountRecipes(id)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	next := count + 1
	if paramInt(params, "expectedVersion") != next {
		return nil, domain.InvalidInput("expectedVersion", fmt.Sprintf("expected next version %d", next))
	}
	rec := Recipe{
		ID: id, Version: next, Hash: plan.Hash, ActorID: actor.ID, ParentID: parentID,
		SnapshotIDs: plan.SnapshotIDs, Operation: plan.Operation, Parameters: plan.Parameters,
	}
	if err := s.Recipes.SaveRecipe(rec); err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	return recipeSaveResult{RecipeID: id, Version: next, Hash: plan.Hash}, nil
}

func (s *Service) loadOwnedRecipe(actor Actor, id string, version int64) (Recipe, *domain.AppError) {
	rec, found, err := s.Recipes.GetRecipe(id, version)
	if err != nil {
		return Recipe{}, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	if !found {
		return Recipe{}, &domain.AppError{Code: domain.ErrNotFound, Message: fmt.Sprintf("recipe not found: %s v%d", id, version)}
	}
	if rec.ActorID != actor.ID {
		return Recipe{}, domain.Forbidden("recipe belongs to another actor")
	}
	return rec, nil
}

func (s *Service) handleRecipeGet(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := recipesReady(s, "recipe_get"); err != nil {
		return nil, err
	}
	return s.loadOwnedRecipe(actor, paramString(params, "recipeId"), paramInt(params, "version"))
}

// runAnalysis executes a saved recipe through the same handlers the
// live operations use — one service, identical masks/values (04).
func (s *Service) runAnalysis(actor Actor, op string, p map[string]any) (any, *domain.AppError) {
	switch op {
	case "quality", "profile":
		return s.handleQuality(actor, p)
	case "compare":
		return s.handleCompare(actor, p)
	case "chart":
		return s.handleChart(actor, p)
	case "indicator":
		return s.handleIndicator(actor, p)
	}
	return nil, domain.InvalidInput("analysisOperation", "unsupported: "+op)
}

func (s *Service) handleRecipeRun(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := recipesReady(s, "recipe_run"); err != nil {
		return nil, err
	}
	if err := s.jobsReady(Operation{ID: "recipe_run"}); err != nil {
		return nil, err
	}
	if s.Artifacts == nil || s.Snapshot == nil {
		return nil, domain.Unavailable("recipe_run (artifact/snapshot store not configured)")
	}
	rec, aerr := s.loadOwnedRecipe(actor, paramString(params, "recipeId"), paramInt(params, "version"))
	if aerr != nil {
		return nil, aerr
	}
	idem := paramString(params, "idempotencyKey")
	// WHY abgeleitete Provider-ID (Plan §4.5): Rezept-Parameter-Serien
	// zuerst, sonst Snapshot-Serien — nie ein hartes Literal.
	recipeProvider := s.providerFromSnapshots(rec.SnapshotIDs)
	if sids := paramStringList(rec.Parameters, "seriesIds"); len(sids) > 0 {
		recipeProvider = s.derivedJobProvider(sids)
	}
	job := Job{
		ID: domain.NewID("job"), ActorID: actor.ID, Kind: "recipe", State: JobQueued, Version: 1,
		ProviderID: recipeProvider,
		Payload:    map[string]any{"recipeId": rec.ID, "version": float64(rec.Version)},
	}
	created, existing, err := s.Jobs.CreateJobIdempotent(job, "recipe_run", idem,
		PayloadHash("recipe_run", rec.ID, fmt.Sprint(rec.Version), rec.Hash))
	if err != nil {
		if strings.HasPrefix(err.Error(), "KEY_REUSE") {
			return nil, &domain.AppError{Code: domain.ErrKeyReuse, Message: "idempotency key reused with different payload"}
		}
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	if existing {
		return created, nil
	}
	cur, terr := s.Jobs.TransitionJob(created.ID, created.Version, JobRunning)
	if terr != nil {
		return nil, &domain.AppError{Code: domain.ErrInvalidState, Message: terr.Error()}
	}
	res, aerr := s.runAnalysis(actor, rec.Operation, rec.Parameters)
	if aerr != nil {
		_, _ = s.Jobs.TransitionJob(cur.ID, cur.Version, JobFailed)
		return nil, aerr
	}
	data, err := json.Marshal(res)
	if err != nil {
		_, _ = s.Jobs.TransitionJob(cur.ID, cur.Version, JobFailed)
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	hash, err := s.Artifacts.PutBytes(data)
	if err != nil {
		_, _ = s.Jobs.TransitionJob(cur.ID, cur.Version, JobFailed)
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	resultHash := PayloadHash("recipe_result", string(data))
	if err := s.Recipes.SetRecipeResult(rec.ID, rec.Version, hash, resultHash); err != nil {
		_, _ = s.Jobs.TransitionJob(cur.ID, cur.Version, JobFailed)
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	cur.Payload["artifactHash"] = hash
	cur.Payload["resultHash"] = resultHash
	cur.Payload["bytes"] = float64(len(data))
	_ = s.Jobs.SetCheckpoint(cur.ID, hash)
	fin, terr := s.Jobs.TransitionJob(cur.ID, cur.Version, JobSucceeded)
	if terr != nil {
		return nil, &domain.AppError{Code: domain.ErrInvalidState, Message: terr.Error()}
	}
	fin.Payload = cur.Payload
	return fin, nil
}
