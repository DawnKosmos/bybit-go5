package app

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/compute"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

type recipeSpec struct {
	SeriesIDs    []string
	Range        domain.Range
	TimeAxis     string
	FieldIDs     []string
	RevisionMode string
	Steps        []map[string]any
	ML           map[string]any // raw ml block, nil when absent
}

type curatePreviewResult struct {
	PlanID          string                  `json:"planId"`
	PlanHash        string                  `json:"planHash"`
	RowsIn          int                     `json:"rowsIn"`
	RowsOut         int                     `json:"rowsOut"`
	QualityDecision string                  `json:"qualityDecision"`
	Fingerprint     string                  `json:"fingerprint"`
	Report          *compute.CurationReport `json:"report"`
	MLCounts        map[string]int          `json:"mlCounts,omitempty"`
	EstimatedBytes  int                     `json:"estimatedBytes"`
}

func recipeCanonicalOf(m map[string]any) string {
	b, _ := json.Marshal(m)
	return string(b)
}

func parseRecipeSpec(snapshots []string, recipe map[string]any, snapSvc *Service) (recipeSpec, *domain.AppError) {
	spec := recipeSpec{TimeAxis: "event", RevisionMode: "snapshot", FieldIDs: append([]string{}, compute.BarFields...)}
	if v, ok := recipe["version"]; ok {
		if f, ok2 := v.(float64); !ok2 || int64(f) != 1 {
			return spec, domain.InvalidInput("recipe.version", "unsupported recipe version (v1: 1)")
		}
	}
	if ax, ok := recipe["timeAxis"].(string); ok && ax != "" {
		spec.TimeAxis = ax
	}
	if spec.TimeAxis != "event" {
		return spec, domain.Unavailable("curate timeAxis " + spec.TimeAxis + " (not stored for bars)")
	}
	if rm, ok := recipe["revisionMode"].(string); ok && rm != "" {
		spec.RevisionMode = rm
	}
	if spec.RevisionMode == "asOfStrict" {
		// WHY: strict receipt-axis selection needs receipt times the
		// bar contract does not store (honest gap, same as quality).
		return spec, domain.Unavailable("asOfStrict revision selection (receipt axis not stored for bars)")
	}
	if spec.RevisionMode != "snapshot" && spec.RevisionMode != "asOfSimulated" {
		return spec, domain.InvalidInput("recipe.revisionMode", "snapshot|asOfStrict|asOfSimulated")
	}
	if ids, ok := recipe["seriesIds"].([]any); ok {
		for _, e := range ids {
			if s, ok2 := e.(string); ok2 && s != "" {
				spec.SeriesIDs = append(spec.SeriesIDs, s)
			}
		}
	}
	if len(spec.SeriesIDs) == 0 && len(snapshots) > 0 && snapSvc != nil && snapSvc.Snapshot != nil {
		if all, err := snapSvc.Snapshot.SnapshotSeries(snapshots[0]); err == nil {
			spec.SeriesIDs = all
		}
	}
	if rm2, ok := recipe["range"].(map[string]any); ok {
		st, _ := rm2["start"].(string)
		en, _ := rm2["end"].(string)
		t1, e1 := time.Parse(time.RFC3339, st)
		t2, e2 := time.Parse(time.RFC3339, en)
		if e1 != nil || e2 != nil || !t2.After(t1) {
			return spec, domain.InvalidInput("recipe.range", "needs start<end RFC3339")
		}
		spec.Range = domain.Range{Start: t1.UTC(), End: t2.UTC()}
	} else {
		return spec, domain.InvalidInput("recipe.range", "range required")
	}
	if fids, ok := recipe["fieldIds"].([]any); ok && len(fids) > 0 {
		spec.FieldIDs = nil
		for _, e := range fids {
			if s, ok2 := e.(string); ok2 {
				spec.FieldIDs = append(spec.FieldIDs, s)
			}
		}
	}
	stepsRaw, ok := recipe["steps"].([]any)
	if !ok || len(stepsRaw) == 0 {
		return spec, domain.InvalidInput("recipe.steps", "ordered steps required")
	}
	for _, e := range stepsRaw {
		m, ok2 := e.(map[string]any)
		if !ok2 {
			return spec, domain.InvalidInput("recipe.steps", "each step must be an object")
		}
		spec.Steps = append(spec.Steps, m)
	}
	if err := compute.ValidateSteps(spec.Steps); err != nil {
		return spec, domain.InvalidInput("recipe.steps", err.Error())
	}
	if ml, ok := recipe["ml"].(map[string]any); ok {
		spec.ML = ml
	}
	return spec, nil
}

func (s *Service) handleCuratePreview(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := s.snapshotReady("curate_preview"); err != nil {
		return nil, err
	}
	if s.CuratePlans == nil {
		return nil, domain.Unavailable("curate_preview (no curate plan store)")
	}
	snapshots := paramStringList(params, "snapshotIds")
	if len(snapshots) == 0 {
		return nil, domain.InvalidInput("snapshotIds", "snapshotIds required")
	}
	for _, snap := range snapshots {
		if !s.Snapshot.SnapshotExists(snap) {
			return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "snapshot not found: " + snap}
		}
	}
	recipe, _ := params["recipe"].(map[string]any)
	spec, aerr := parseRecipeSpec(snapshots, recipe, s)
	if aerr != nil {
		return nil, aerr
	}
	if spec.ML != nil && s.MLWriter == nil {
		return nil, domain.Unavailable("curate ml (no ML parquet writer configured)")
	}
	out, rep, parents, aerr := s.runCuratePipeline(spec, snapshots)
	if aerr != nil {
		return nil, aerr
	}
	if rep == nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: "curation produced no report", Retryable: true}
	}
	var mlCounts map[string]int
	if spec.ML != nil {
		opts, aerr := s.mlOptions(spec)
		if aerr != nil {
			return nil, aerr
		}
		res, err := compute.BuildExamples(rowsBySeries(out), opts)
		if err != nil {
			return nil, domain.InvalidInput("recipe.ml", err.Error())
		}
		mlCounts = res.Counts
	}
	outJSON, _ := json.Marshal(out)
	plan := CuratePlan{
		ID: domain.NewID("cplan"), ActorID: actor.ID, SnapshotIDs: snapshots,
		SeriesIDs: spec.SeriesIDs, Range: spec.Range, TimeAxis: spec.TimeAxis,
		FieldIDs: spec.FieldIDs, Recipe: recipe, Parents: parents,
		RowsIn: rep.RowsIn, QualityDecision: rep.GateDecision,
	}
	plan.Fingerprint = PayloadHash("curate", strings.Join(parents, ","), recipeCanonicalOf(recipe), PayloadHash("rows", string(outJSON)))
	plan.PlanHash = PayloadHash("curate_preview", plan.ID, plan.Fingerprint)
	if err := s.CuratePlans.SaveCuratePlan(plan); err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	return curatePreviewResult{
		PlanID: plan.ID, PlanHash: plan.PlanHash, RowsIn: rep.RowsIn, RowsOut: rep.RowsOut,
		QualityDecision: rep.GateDecision, Fingerprint: plan.Fingerprint, Report: rep,
		MLCounts: mlCounts, EstimatedBytes: len(outJSON),
	}, nil
}

// handleCurateStart mirrors export_start: hash-bound idempotent job,
// inline execution into a CAS artifact (JSON rows, or ML-Parquet plus
// JSON manifest when the recipe carries an ml block).
func (s *Service) handleCurateStart(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := s.jobsReady(Operation{ID: "curate_start"}); err != nil {
		return nil, err
	}
	if s.CuratePlans == nil || s.Snapshot == nil || s.Artifacts == nil {
		return nil, domain.Unavailable("curate_start (curate store not configured)")
	}
	planID := paramString(params, "planId")
	planHash := paramString(params, "planHash")
	idem := paramString(params, "idempotencyKey")
	plan, found, err := s.CuratePlans.GetCuratePlan(planID)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	if !found {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "curate plan not found: " + planID}
	}
	if plan.ActorID != actor.ID {
		return nil, domain.Forbidden("curate plan belongs to another actor")
	}
	if plan.PlanHash != planHash {
		return nil, &domain.AppError{Code: domain.ErrStalePlan, Message: "curate plan hash mismatch"}
	}
	if plan.QualityDecision != "pass" {
		return nil, &domain.AppError{Code: domain.ErrQualityGate, Message: "quality gate failed: " + plan.QualityDecision}
	}
	job := Job{
		ID: domain.NewID("job"), ActorID: actor.ID, Kind: "curate", State: JobQueued, Version: 1,
		PlanID: plan.ID, ProviderID: s.derivedJobProvider(plan.SeriesIDs),
		Payload: map[string]any{"planId": plan.ID},
	}
	created, existing, err := s.Jobs.CreateJobIdempotent(job, "curate_start", idem, PayloadHash("curate_start", planID, planHash))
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
	fail := func(aerr *domain.AppError) (any, *domain.AppError) {
		_, _ = s.Jobs.TransitionJob(cur.ID, cur.Version, JobFailed)
		return nil, aerr
	}
	spec, aerr := parseRecipeSpec(plan.SnapshotIDs, plan.Recipe, s)
	if aerr != nil {
		return fail(aerr)
	}
	out, rep, _, aerr := s.runCuratePipeline(spec, plan.SnapshotIDs)
	if aerr != nil {
		return fail(aerr)
	}
	if rep.GateDecision != "pass" {
		return fail(&domain.AppError{Code: domain.ErrQualityGate, Message: "quality gate failed: " + rep.GateDecision})
	}
	cur.Payload["fingerprint"] = plan.Fingerprint
	cur.Payload["rowsOut"] = float64(rep.RowsOut)
	if spec.ML != nil {
		if s.MLWriter == nil {
			return fail(domain.Unavailable("curate ml (no ML parquet writer configured)"))
		}
		opts, aerr := s.mlOptions(spec)
		if aerr != nil {
			return fail(aerr)
		}
		res, err := compute.BuildExamples(rowsBySeries(out), opts)
		if err != nil {
			return fail(domain.InvalidInput("recipe.ml", err.Error()))
		}
		var buf bytes.Buffer
		if err := s.MLWriter(&buf, res.Examples); err != nil {
			return fail(&domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true})
		}
		hash, err := s.Artifacts.PutBytes(buf.Bytes())
		if err != nil {
			return fail(&domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true})
		}
		manifest, _ := json.Marshal(map[string]any{
			"fingerprint": plan.Fingerprint, "report": rep, "ml": res,
			"mode": opts.Mode, "parents": plan.Parents,
		})
		mhash, err := s.Artifacts.PutBytes(manifest)
		if err != nil {
			return fail(&domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true})
		}
		cur.Payload["artifactHash"] = hash
		cur.Payload["manifestHash"] = mhash
		cur.Payload["bytes"] = float64(buf.Len())
		_ = s.Jobs.SetCheckpoint(cur.ID, hash)
	} else {
		data, _ := json.Marshal(map[string]any{"rows": out, "report": rep, "fingerprint": plan.Fingerprint})
		hash, err := s.Artifacts.PutBytes(data)
		if err != nil {
			return fail(&domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true})
		}
		cur.Payload["artifactHash"] = hash
		cur.Payload["bytes"] = float64(len(data))
		_ = s.Jobs.SetCheckpoint(cur.ID, hash)
	}
	fin, terr := s.Jobs.TransitionJob(cur.ID, cur.Version, JobSucceeded)
	if terr != nil {
		return nil, &domain.AppError{Code: domain.ErrInvalidState, Message: terr.Error()}
	}
	fin.Payload = cur.Payload
	return fin, nil
}
