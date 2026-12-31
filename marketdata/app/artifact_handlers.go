package app

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io/fs"
	"strings"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// SnapshotListResult is the snapshots_list payload (plan §5 step 2).
type SnapshotListResult struct {
	Items []SnapshotInfo `json:"items"`
}

// ArtifactDownloadResult carries base64 bytes plus provenance so the
// browser can verify sha256 before saving (plan §4.1/§7.2).
type ArtifactDownloadResult struct {
	ArtifactID    string `json:"artifactId"`
	FileName      string `json:"fileName"`
	SHA256        string `json:"sha256"`
	Size          int    `json:"size"`
	ContentBase64 string `json:"contentBase64"`
}

func (s *Service) handleSnapshotsList(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := s.snapshotReady("snapshots_list"); err != nil {
		return nil, err
	}
	seriesID := paramString(params, "seriesId")
	if strings.TrimSpace(seriesID) == "" {
		return nil, domain.InvalidInput("seriesId", "seriesId required")
	}
	items, err := s.Snapshot.ListSnapshots(seriesID)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	if items == nil {
		items = []SnapshotInfo{}
	}
	return SnapshotListResult{Items: items}, nil
}

func (s *Service) handleArtifactDownload(actor Actor, params map[string]any) (any, *domain.AppError) {
	if s.Artifacts == nil {
		return nil, domain.Unavailable("artifact_download (no artifact store configured)")
	}
	artifactID := paramString(params, "artifactId")
	// WHY strict shape gate: CASPath slices the first two chars into a
	// directory, so a malformed id must never reach the filesystem.
	if !validSHA256Hex(artifactID) {
		return nil, domain.InvalidInput("artifactId", "artifactId must be a 64-char lowercase sha256 hex")
	}
	data, err := s.Artifacts.GetBytes(artifactID)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "artifact not found: " + artifactID}
		}
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: "artifact read failed: " + err.Error(), Retryable: true}
	}
	// WHY re-hash here: the browser download gate relies on sha256 ==
	// artifactHash from export_start (plan §4.1); a store returning
	// mismatched bytes must block instead of handing out corrupt data.
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if got != artifactID {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: "artifact integrity check failed for " + artifactID}
	}
	name, aerr := s.deriveArtifactFileName(artifactID)
	if aerr != nil {
		return nil, aerr
	}
	return ArtifactDownloadResult{
		ArtifactID:    artifactID,
		FileName:      name,
		SHA256:        got,
		Size:          len(data),
		ContentBase64: base64.StdEncoding.EncodeToString(data),
	}, nil
}

func validSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// deriveArtifactFileName builds the download name from the export job
// and its pinned plan (plan §5 example: bybit_spot_BTCUSDT_<start>_<end>_<profile>.<ext>).
// Without matching metadata it falls back to artifact_<hash12> instead
// of inventing series/range/profile.
func (s *Service) deriveArtifactFileName(artifactID string) (string, *domain.AppError) {
	short := artifactID
	if len(short) > 12 {
		short = short[:12]
	}
	fallback := "artifact_" + short
	if s.Jobs == nil || s.ExportPlans == nil {
		return fallback, nil
	}
	jobs, err := s.Jobs.ListJobs("", "")
	if err != nil {
		return "", &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	// ListJobs is oldest-first; the last matching export job wins.
	var matched *Job
	for i := range jobs {
		if jobs[i].Kind == "export" && jobs[i].Checkpoint == artifactID {
			j := jobs[i]
			matched = &j
		}
	}
	if matched == nil {
		return fallback, nil
	}
	planID, _ := matched.Payload["planId"].(string)
	if planID == "" {
		planID = matched.PlanID
	}
	if planID == "" {
		return fallback, nil
	}
	plan, found, err := s.ExportPlans.GetExportPlan(planID)
	if err != nil {
		return "", &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	if !found {
		return fallback, nil
	}
	// WHY refuse to name without a range: "0001-01-01" would be a lie.
	if plan.Range.Start.IsZero() || plan.Range.End.IsZero() {
		return fallback, nil
	}
	provider := sanitizeFileComponent(matched.ProviderID)
	if provider == "" {
		provider = "bybit"
	}
	parts := []string{provider}
	if plan.ResultArtifactID == "" {
		seriesID, aerr := s.exportSeriesID(plan)
		if aerr != nil {
			return "", aerr
		}
		if seriesID != "" {
			market, symbol := s.seriesLabel(seriesID)
			if market != "" {
				parts = append(parts, market)
			}
			parts = append(parts, symbol)
		}
	}
	parts = append(parts,
		plan.Range.Start.UTC().Format("2006-01-02"),
		plan.Range.End.UTC().Format("2006-01-02"),
		plan.Profile,
	)
	for i := range parts {
		parts[i] = sanitizeFileComponent(parts[i])
	}
	return strings.Join(parts, "_") + "." + profileExtension(plan.Profile), nil
}

func (s *Service) exportSeriesID(plan ExportPlan) (string, *domain.AppError) {
	if s.Snapshot == nil {
		return "", nil
	}
	for _, snap := range plan.SnapshotIDs {
		series, err := s.Snapshot.SnapshotSeries(snap)
		if err != nil {
			return "", &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
		}
		if len(series) > 0 {
			return series[0], nil
		}
	}
	return "", nil
}

// seriesLabel derives market + symbol from the series naming convention
// (instr_<market>_<symbol>) and overrides the symbol from the catalog
// when registered (plan §5 filename must carry series identity).
func (s *Service) seriesLabel(seriesID string) (string, string) {
	market, symbol := "", seriesID
	if strings.HasPrefix(seriesID, "instr_") {
		rest := seriesID[len("instr_"):]
		if idx := strings.Index(rest, "_"); idx > 0 {
			market = rest[:idx]
			symbol = rest[idx+1:]
		}
	}
	if s.Coverage != nil {
		if sym, ok := s.Coverage.InstrumentSymbol(seriesID); ok && sym != "" {
			symbol = sym
		}
	}
	if symbol == "" {
		symbol = "series"
	}
	return market, symbol
}

func sanitizeFileComponent(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '.', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

// profileExtension maps known export profiles to file extensions; an
// unknown profile gets .bin so no false format is claimed.
func profileExtension(profile string) string {
	switch profile {
	case "new-csv", "analysis-csv":
		return "csv"
	case "parquet", "ml-parquet":
		return "parquet"
	case "analysis-json":
		return "json"
	}
	return "bin"
}
