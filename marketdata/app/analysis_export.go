package app

import (
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/outputs"
)

// Analysis-result exports (03): aggregate-only rendering of recipe
// results in analysis-json/analysis-csv profiles.

// analysisRows extracts aggregate rows from a stored recipe result.
func analysisRows(data []byte) ([]map[string]any, *domain.AppError) {
	items, err := parseResultItems(data)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: "result artifact undecodable: " + err.Error(), Retryable: true}
	}
	rows := []map[string]any{}
	for _, it := range items {
		if m, ok := it.(map[string]any); ok {
			rows = append(rows, m)
		}
	}
	return rows, nil
}

// renderAnalysisResult renders a recipe result artifact in an analysis
// profile: JSON passes through byte-identical, CSV flattens rows (03).
func (s *Service) renderAnalysisResult(profile, artifactID string) ([]byte, *domain.AppError) {
	raw, err := s.Artifacts.GetBytes(artifactID)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "result artifact not found: " + artifactID}
	}
	if profile == "analysis-json" {
		return raw, nil
	}
	rows, aerr := analysisRows(raw)
	if aerr != nil {
		return nil, aerr
	}
	b, err := outputs.WriteAnalysisCSV(rows)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	return b, nil
}

// handleAnalysisExportPreview binds an export plan to a recipe result
// artifact (03): aggregate-only export, reproducible fingerprint.
func (s *Service) handleAnalysisExportPreview(actor Actor, profile, resultID string) (any, *domain.AppError) {
	if !outputs.AnalysisProfiles[profile] {
		return nil, domain.InvalidInput("profile", "result exports need analysis-json|analysis-csv")
	}
	if s.Artifacts == nil {
		return nil, domain.Unavailable("export_preview (no artifact store)")
	}
	raw, err := s.Artifacts.GetBytes(resultID)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "result artifact not found: " + resultID}
	}
	rows, aerr := analysisRows(raw)
	if aerr != nil {
		return nil, aerr
	}
	rendered, aerr := s.renderAnalysisResult(profile, resultID)
	if aerr != nil {
		return nil, aerr
	}
	plan := ExportPlan{
		ID: domain.NewID("eplan"), ActorID: actor.ID, Profile: profile,
		ResultArtifactID: resultID, Rows: len(rows),
	}
	plan.ContentHash = PayloadHash("analysis-content", string(raw))
	plan.Fingerprint = PayloadHash("analysis-export", profile, resultID, plan.ContentHash)
	plan.PlanHash = PayloadHash("export_preview", plan.ID, plan.Fingerprint, profile)
	if err := s.ExportPlans.SaveExportPlan(plan); err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	return exportPreviewResult{
		PlanID: plan.ID, PlanHash: plan.PlanHash, Profile: profile, Rows: len(rows),
		EstimatedBytes: len(rendered), Fingerprint: plan.Fingerprint, QualityDecision: "pass",
		ContentHash: plan.ContentHash,
	}, nil
}
