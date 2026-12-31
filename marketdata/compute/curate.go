package compute

import (
	"fmt"
	"sort"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

type StepReport struct {
	Step     int    `json:"step"`
	Type     string `json:"type"`
	Affected int    `json:"affected"`
	Excluded int    `json:"excluded"`
	Reason   string `json:"reason,omitempty"`
}

type ScaleParam struct {
	Mean string `json:"mean"`
	Std  string `json:"std"`
}

type CurationReport struct {
	RowsIn       int                   `json:"rowsIn"`
	RowsOut      int                   `json:"rowsOut"`
	Steps        []StepReport          `json:"steps"`
	ImputedRows  []string              `json:"imputedRows"`
	JoinRows     int                   `json:"joinRows"`
	SplitCounts  map[string]int        `json:"splitCounts"`
	Exclusions   map[string]int        `json:"exclusions"`
	ScaleParams  map[string]ScaleParam `json:"scaleParams,omitempty"`
	GateDecision string                `json:"gateDecision"`
}

// CurateOptions carries app-supplied context the pipeline cannot know:
// asOfJoin sources (other snapshots) and the quality-gate closure over
// listing/coverage knowledge (app layer, 02).
type CurateOptions struct {
	Join map[string][]domain.Bar // seriesID -> other-snapshot bars
	Gate func(rows []CuratedRow) string
}

func newReport(rowsIn int) *CurationReport {
	return &CurationReport{
		RowsIn: rowsIn, Steps: []StepReport{}, ImputedRows: []string{},
		SplitCounts: map[string]int{}, Exclusions: map[string]int{}, GateDecision: "pass",
	}
}

func sortRows(rows []CuratedRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].SeriesID != rows[j].SeriesID {
			return rows[i].SeriesID < rows[j].SeriesID
		}
		return rows[i].OpenTime.Before(rows[j].OpenTime)
	})
}

// ApplySteps runs the validated ordered recipe (09 step types only).
func ApplySteps(rows []CuratedRow, steps []map[string]any, opts CurateOptions) ([]CuratedRow, *CurationReport, error) {
	sortRows(rows) // steps are order-sensitive; canonical order first
	rep := newReport(len(rows))
	for i, raw := range steps {
		typ, _ := raw["type"].(string)
		sr := StepReport{Step: i, Type: typ}
		var err error
		switch typ {
		case "project":
			rows, sr.Affected, err = stepProject(rows, raw)
		case "resample":
			rows, sr.Affected, sr.Excluded, err = stepResample(rows, raw)
		case "asOfJoin":
			rows, sr.Affected, err = stepAsOfJoin(rows, raw, opts.Join)
			rep.JoinRows += sr.Affected
		case "pastImpute":
			rows, sr.Affected, rep.ImputedRows, err = stepPastImpute(rows, raw, rep.ImputedRows)
		case "indicator":
			rows, sr.Affected, err = stepIndicator(rows, raw)
		case "qualityGate":
			decision := "pass"
			if opts.Gate != nil {
				decision = opts.Gate(rows)
			}
			rep.GateDecision = decision
			if decision != "pass" {
				sr.Reason = decision
				rep.Steps = append(rep.Steps, sr)
				return rows, rep, fmt.Errorf("quality gate: %s", decision)
			}
		case "split":
			rows, sr.Affected, sr.Excluded, err = stepSplit(rows, raw, rep)
		case "scale":
			rows, sr.Affected, err = stepScale(rows, raw, rep)
		default:
			err = fmt.Errorf("unknown step type %q", typ)
		}
		if err != nil {
			sr.Reason = err.Error()
			rep.Steps = append(rep.Steps, sr)
			return rows, rep, err
		}
		rep.Steps = append(rep.Steps, sr)
	}
	sortRows(rows)
	rep.RowsOut = len(rows)
	for _, r := range rows {
		if r.Split != "" {
			rep.SplitCounts[r.Split]++
		}
	}
	return rows, rep, nil
}

func stepProject(rows []CuratedRow, raw map[string]any) ([]CuratedRow, int, error) {
	fields, err := stepFields(raw)
	if err != nil {
		return rows, 0, err
	}
	keep := map[string]bool{}
	for _, f := range fields {
		keep[f] = true
	}
	affected := 0
	for i := range rows {
		changed := false
		for f, p := range rows[i].Presence {
			if p == domain.Present && !keep[f] {
				rows[i].Presence[f] = domain.Missing
				delete(rows[i].Values, f)
				changed = true
			}
		}
		if changed {
			affected++
		}
	}
	return rows, affected, nil
}

func stepPastImpute(rows []CuratedRow, raw map[string]any, imputed []string) ([]CuratedRow, int, []string, error) {
	fields, err := stepFields(raw)
	if err != nil {
		return rows, 0, imputed, err
	}
	maxAgeMs, err := stepInt(raw, "maxAgeMs", true)
	if err != nil {
		return rows, 0, imputed, err
	}
	maxAge := time.Duration(maxAgeMs) * time.Millisecond
	affected := 0
	// Per-series scan; source = last originally-present value (an
	// imputed value never extends the age chain — past-only rule, 04).
	lastVal := map[string]string{}
	lastAt := map[string]time.Time{}
	prevSeries := ""
	for i := range rows {
		r := &rows[i]
		if r.SeriesID != prevSeries {
			lastVal, lastAt, prevSeries = map[string]string{}, map[string]time.Time{}, r.SeriesID
		}
		changed := false
		for _, f := range fields {
			if r.Presence[f] == domain.Present && !r.Imputed[f] {
				lastVal[f] = r.Values[f]
				lastAt[f] = r.OpenTime
				continue
			}
			if r.Presence[f] != domain.Present {
				if v, ok := lastVal[f]; ok && r.OpenTime.Sub(lastAt[f]) <= maxAge {
					r.Values[f] = v
					r.Presence[f] = domain.Present
					if r.Imputed == nil {
						r.Imputed = map[string]bool{}
					}
					r.Imputed[f] = true
					changed = true
				}
			}
		}
		if changed {
			affected++
			imputed = append(imputed, r.ID())
		}
	}
	return rows, affected, imputed, nil
}

func stepAsOfJoin(rows []CuratedRow, raw map[string]any, join map[string][]domain.Bar) ([]CuratedRow, int, error) {
	fields, err := stepFields(raw)
	if err != nil {
		return rows, 0, err
	}
	tolMs, err := stepInt(raw, "toleranceMs", true)
	if err != nil {
		return rows, 0, err
	}
	tol := time.Duration(tolMs) * time.Millisecond
	affected := 0
	for i := range rows {
		r := &rows[i]
		src := join[r.SeriesID]
		var best *domain.Bar
		for j := range src {
			o := &src[j]
			if o.OpenTime.After(r.OpenTime) {
				break
			}
			if r.OpenTime.Sub(o.OpenTime) <= tol {
				best = o
			}
		}
		if best == nil {
			continue
		}
		changed := false
		for _, f := range fields {
			if best.Presence[f] == domain.Present {
				// WHY overwrite only missing: the base snapshot owns
				// its observed values; the join fills gaps (04).
				if r.Presence[f] != domain.Present {
					r.Values[f] = barField(*best, f)
					r.Presence[f] = domain.Present
					changed = true
				}
			}
		}
		if changed {
			affected++
		}
	}
	return rows, affected, nil
}
