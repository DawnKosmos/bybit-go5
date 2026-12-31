package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/outputs"
)

type exportPreviewResult struct {
	PlanID          string `json:"planId"`
	PlanHash        string `json:"planHash"`
	Profile         string `json:"profile"`
	Rows            int    `json:"rows"`
	EstimatedBytes  int    `json:"estimatedBytes"`
	Fingerprint     string `json:"fingerprint"`
	QualityDecision string `json:"qualityDecision"`
	ContentHash     string `json:"contentHash"`
}

func (s *Service) collectExportBars(p ExportPlan) ([]domain.Bar, []string, *domain.AppError) {
	var bars []domain.Bar
	var parents []string
	for _, snap := range p.SnapshotIDs {
		entries, err := s.Snapshot.SnapshotManifestEntries(snap)
		if err != nil {
			return nil, nil, &domain.AppError{Code: domain.ErrNotFound, Message: err.Error()}
		}
		parents = append(parents, entries...)
		seriesList, err := s.Snapshot.SnapshotSeries(snap)
		if err != nil {
			return nil, nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
		}
		for _, sid := range seriesList {
			sb, err := s.Snapshot.SnapshotBars(snap, sid, p.Range)
			if err != nil {
				return nil, nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
			}
			bars = append(bars, sb...)
		}
	}
	return bars, parents, nil
}

func (s *Service) renderExport(profile string, bars []domain.Bar, fields []string) ([]byte, *domain.AppError) {
	switch profile {
	case "new-csv":
		b, err := outputs.WriteNewCSV(bars, fields)
		if err != nil {
			return nil, domain.InvalidInput("fields", err.Error())
		}
		return b, nil
	case "parquet", "ml-parquet":
		if s.ParquetWriter == nil {
			return nil, domain.Unavailable("parquet profile (no writer configured)")
		}
		b, err := outputs.WriteParquet(bars, s.ParquetWriter)
		if err != nil {
			return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
		}
		return b, nil
	}
	return nil, domain.InvalidInput("profile", "unsupported profile: "+profile)
}

// qualityGateDecision evaluates the optional recipe quality gate (04):
// minCoverage (decimal string) and requiredFields are enforced for THIS
// product only; an unknown required value fails the gate.
func (s *Service) qualityGateDecision(p ExportPlan, bars []domain.Bar, recipe map[string]any) string {
	decision := "pass"
	qg, _ := recipe["qualityGate"].(map[string]any)
	if qg == nil {
		return decision
	}
	if mc, ok := qg["minCoverage"].(string); mc != "" && ok {
		seriesSet := map[string]bool{}
		for _, b := range bars {
			seriesSet[b.SeriesID] = true
		}
		for sid := range seriesSet {
			listing, known := s.Snapshot.ListingStart(sid)
			if !known {
				return "fail:unknown-listing-" + sid
			}
			var times []time.Time
			for _, b := range bars {
				if b.SeriesID == sid {
					times = append(times, b.OpenTime)
				}
			}
			rep := domain.CheckSlots(p.Range, listing, time.Time{}, times)
			if rep.Coverage == nil || !domain.DecimalGE(*rep.Coverage, mc) {
				cov := "<null>"
				if rep.Coverage != nil {
					cov = *rep.Coverage
				}
				return fmt.Sprintf("fail:coverage %s < %s (%s)", cov, mc, sid)
			}
		}
	}
	if reqRaw, ok := qg["requiredFields"].([]any); ok {
		for _, rv := range reqRaw {
			f, _ := rv.(string)
			for _, b := range bars {
				if b.Presence[f] != domain.Present {
					return "fail:required-field-missing-" + f
				}
			}
		}
	}
	return decision
}

func recipeCanonical(params map[string]any) string {
	b, _ := json.Marshal(params["recipe"])
	return string(b)
}

func (s *Service) handleExportPreview(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := s.snapshotReady("export_preview"); err != nil {
		return nil, err
	}
	if s.ExportPlans == nil {
		return nil, domain.Unavailable("export_preview (no export plan store)")
	}
	profile := paramString(params, "profile")
	if profile == "legacy-csv" || strings.HasPrefix(profile, "legacy") {
		return nil, domain.Unavailable("legacy-csv profile (locked until external consumer contract, 09 R3)")
	}
	if resultID := paramString(params, "resultArtifactId"); resultID != "" {
		return s.handleAnalysisExportPreview(actor, profile, resultID)
	}
	if !outputs.DatasetProfiles[profile] {
		return nil, domain.InvalidInput("profile", "unsupported profile: "+profile)
	}
	snapshots := paramStringList(params, "snapshotIds")
	if len(snapshots) == 0 {
		return nil, domain.InvalidInput("snapshotIds", "snapshotIds required")
	}
	r, aerr := paramRange(params)
	if aerr != nil {
		return nil, aerr
	}
	fields := paramStringList(params, "fieldIds")
	if len(fields) == 0 {
		return nil, domain.InvalidInput("fieldIds", "fieldIds required for dataset profiles")
	}
	recipe, _ := params["recipe"].(map[string]any)
	plan := ExportPlan{
		ID: domain.NewID("eplan"), ActorID: actor.ID, Profile: profile,
		SnapshotIDs: snapshots, Range: r, FieldIDs: fields,
	}
	bars, parents, aerr2 := s.collectExportBars(plan)
	if aerr2 != nil {
		return nil, aerr2
	}
	contentHash, err := outputs.ContentHashBars(bars, fields)
	if err != nil {
		return nil, domain.InvalidInput("fieldIds", err.Error())
	}
	plan.ContentHash = contentHash
	plan.Fingerprint = outputs.Fingerprint(profile, parents, fields, contentHash+recipeCanonical(params))
	plan.QualityDecision = s.qualityGateDecision(plan, bars, recipe)
	plan.Rows = len(bars)
	plan.PlanHash = PayloadHash("export_preview", plan.ID, plan.Fingerprint, profile)
	rendered, aerr3 := s.renderExport(profile, bars, fields)
	if aerr3 != nil {
		return nil, aerr3
	}
	if err := s.ExportPlans.SaveExportPlan(plan); err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	return exportPreviewResult{
		PlanID: plan.ID, PlanHash: plan.PlanHash, Profile: profile, Rows: len(bars),
		EstimatedBytes: len(rendered), Fingerprint: plan.Fingerprint,
		QualityDecision: plan.QualityDecision, ContentHash: contentHash,
	}, nil
}

func (s *Service) handleExportStart(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := s.jobsReady(Operation{ID: "export_start"}); err != nil {
		return nil, err
	}
	if s.ExportPlans == nil || s.Snapshot == nil || s.Artifacts == nil {
		return nil, domain.Unavailable("export_start (export store not configured)")
	}
	planID := paramString(params, "planId")
	planHash := paramString(params, "planHash")
	idem := paramString(params, "idempotencyKey")
	plan, found, err := s.ExportPlans.GetExportPlan(planID)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	if !found {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "export plan not found: " + planID}
	}
	if plan.ActorID != actor.ID {
		return nil, domain.Forbidden("export plan belongs to another actor")
	}
	if plan.PlanHash != planHash {
		return nil, &domain.AppError{Code: domain.ErrStalePlan, Message: "export plan hash mismatch"}
	}
	if strings.HasPrefix(plan.QualityDecision, "fail") {
		return nil, &domain.AppError{Code: domain.ErrQualityGate, Message: "quality gate failed: " + plan.QualityDecision}
	}
	job := Job{
		ID: domain.NewID("job"), ActorID: actor.ID, Kind: "export", State: JobQueued, Version: 1,
		PlanID: plan.ID, ProviderID: s.providerFromSnapshots(plan.SnapshotIDs),
		Payload: map[string]any{"planId": plan.ID, "profile": plan.Profile},
	}
	created, existing, err := s.Jobs.CreateJobIdempotent(job, "export_start", idem, PayloadHash("export_start", planID, planHash))
	if err != nil {
		if strings.HasPrefix(err.Error(), "KEY_REUSE") {
			return nil, &domain.AppError{Code: domain.ErrKeyReuse, Message: "idempotency key reused with different payload"}
		}
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	if existing {
		return created, nil
	}
	// Inline execution (A5): render -> CAS artifact -> terminal job.
	cur, terr := s.Jobs.TransitionJob(created.ID, created.Version, JobRunning)
	if terr != nil {
		return nil, &domain.AppError{Code: domain.ErrInvalidState, Message: terr.Error()}
	}
	var data []byte
	var aerr *domain.AppError
	if plan.ResultArtifactID != "" {
		data, aerr = s.renderAnalysisResult(plan.Profile, plan.ResultArtifactID)
		if aerr != nil {
			_, _ = s.Jobs.TransitionJob(cur.ID, cur.Version, JobFailed)
			return nil, aerr
		}
	} else {
		bars, _, aerr := s.collectExportBars(plan)
		if aerr != nil {
			_, _ = s.Jobs.TransitionJob(cur.ID, cur.Version, JobFailed)
			return nil, aerr
		}
		data, aerr = s.renderExport(plan.Profile, bars, plan.FieldIDs)
		if aerr != nil {
			_, _ = s.Jobs.TransitionJob(cur.ID, cur.Version, JobFailed)
			return nil, aerr
		}
	}
	hash, err := s.Artifacts.PutBytes(data)
	if err != nil {
		_, _ = s.Jobs.TransitionJob(cur.ID, cur.Version, JobFailed)
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	cur.Payload["artifactHash"] = hash
	cur.Payload["fingerprint"] = plan.Fingerprint
	cur.Payload["bytes"] = float64(len(data))
	// Payload persistence: checkpoint field carries the artifact hash ref.
	_ = s.Jobs.SetCheckpoint(cur.ID, hash)
	fin, terr := s.Jobs.TransitionJob(cur.ID, cur.Version, JobSucceeded)
	if terr != nil {
		return nil, &domain.AppError{Code: domain.ErrInvalidState, Message: terr.Error()}
	}
	fin.Payload = cur.Payload
	return fin, nil
}
