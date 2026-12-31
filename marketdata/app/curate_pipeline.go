package app

import (
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/compute"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// Curate pipeline assembly shared by preview/start (gate closure over
// snapshot listing knowledge, row collection, asOfJoin sources).

func (s *Service) curateGate(spec recipeSpec) func(rows []compute.CuratedRow) string {
	// Extract qualityGate step params once; closure evaluates coverage
	// per series via the snapshot listing knowledge (02 CheckSlots).
	var minCov string
	var required []string
	for _, st := range spec.Steps {
		if st["type"] != "qualityGate" {
			continue
		}
		if v, ok := st["minCoverage"].(string); ok {
			minCov = v
		}
		if rv, ok := st["requiredFieldIds"].([]any); ok {
			for _, e := range rv {
				if str, ok2 := e.(string); ok2 {
					required = append(required, str)
				}
			}
		}
	}
	if minCov == "" && len(required) == 0 {
		return nil
	}
	return func(rows []compute.CuratedRow) string {
		if minCov != "" {
			bySeries := map[string][]time.Time{}
			for _, r := range rows {
				bySeries[r.SeriesID] = append(bySeries[r.SeriesID], r.OpenTime)
			}
			for sid, times := range bySeries {
				listing, known := s.Snapshot.ListingStart(sid)
				if !known {
					return "fail:unknown-listing-" + sid
				}
				rep := domain.CheckSlots(spec.Range, listing, time.Time{}, times)
				if rep.Coverage == nil || !domain.DecimalGE(*rep.Coverage, minCov) {
					return "fail:coverage " + sid
				}
			}
		}
		for _, r := range rows {
			for _, f := range required {
				if r.Presence[f] != domain.Present {
					return "fail:required-field-missing-" + f + "@" + r.ID()
				}
			}
		}
		return "pass"
	}
}

func (s *Service) collectCurateRows(snapshots, seriesIDs []string, r domain.Range) ([]compute.CuratedRow, []string, *domain.AppError) {
	var rows []compute.CuratedRow
	var parents []string
	for _, snap := range snapshots {
		entries, err := s.Snapshot.SnapshotManifestEntries(snap)
		if err != nil {
			return nil, nil, &domain.AppError{Code: domain.ErrNotFound, Message: err.Error()}
		}
		parents = append(parents, entries...)
		for _, sid := range seriesIDs {
			bars, aerr := s.loadSeriesBars(snap, sid, r)
			if aerr != nil {
				continue // series absent in this snapshot: noted via parents
			}
			rows = append(rows, compute.BarsToRows(bars)...)
		}
	}
	return rows, parents, nil
}

func (s *Service) joinSources(steps []map[string]any, seriesIDs []string) map[string][]domain.Bar {
	join := map[string][]domain.Bar{}
	for _, st := range steps {
		if st["type"] != "asOfJoin" {
			continue
		}
		other, _ := st["otherSnapshotId"].(string)
		if other == "" || !s.Snapshot.SnapshotExists(other) {
			continue
		}
		for _, sid := range seriesIDs {
			bars, err := s.Snapshot.SnapshotBars(other, sid, domain.Range{Start: barsStart(), End: barsEnd()})
			if err == nil {
				join[sid] = append(join[sid], bars...)
			}
		}
	}
	return join
}

func (s *Service) runCuratePipeline(spec recipeSpec, snapshots []string) ([]compute.CuratedRow, *compute.CurationReport, []string, *domain.AppError) {
	rows, parents, aerr := s.collectCurateRows(snapshots, spec.SeriesIDs, spec.Range)
	if aerr != nil {
		return nil, nil, nil, aerr
	}
	out, rep, err := compute.ApplySteps(rows, spec.Steps, compute.CurateOptions{
		Join: s.joinSources(spec.Steps, spec.SeriesIDs),
		Gate: s.curateGate(spec),
	})
	if err != nil {
		if rep != nil && rep.GateDecision != "pass" {
			// Gate failure is a decision, not an execution error: the
			// caller records it on the plan (preview shows, start refuses).
			return out, rep, parents, nil
		}
		return nil, rep, nil, domain.InvalidInput("recipe.steps", err.Error())
	}
	return out, rep, parents, nil
}
