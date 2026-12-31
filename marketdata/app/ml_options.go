package app

import (
	"fmt"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/compute"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// ML block parsing for curate recipes (09 ml fields).

func parseMLDuration(v any) (time.Duration, error) {
	switch t := v.(type) {
	case float64:
		return time.Duration(t) * time.Millisecond, nil
	case string:
		return compute.ParseRaster(t)
	}
	return 0, fmt.Errorf("duration must be ms number or raster string")
}

func (s *Service) mlOptions(spec recipeSpec) (compute.MLOptions, *domain.AppError) {
	ml := spec.ML
	opts := compute.MLOptions{FieldIDs: spec.FieldIDs, RangeStart: spec.Range.Start, RangeEnd: spec.Range.End}
	get := func(name string, required bool) (time.Duration, *domain.AppError) {
		v, ok := ml[name]
		if !ok {
			if required {
				return 0, domain.InvalidInput("recipe.ml."+name, "required")
			}
			return 0, nil
		}
		d, err := parseMLDuration(v)
		if err != nil {
			return 0, domain.InvalidInput("recipe.ml."+name, err.Error())
		}
		return d, nil
	}
	var aerr *domain.AppError
	if opts.FeatureWindow, aerr = get("featureWindow", true); aerr != nil {
		return opts, aerr
	}
	if opts.Step, aerr = get("step", true); aerr != nil {
		return opts, aerr
	}
	if opts.Horizon, aerr = get("horizon", false); aerr != nil {
		return opts, aerr
	}
	if opts.Embargo, aerr = get("embargo", false); aerr != nil {
		return opts, aerr
	}
	if v, ok := ml["labelDefinition"].(string); ok {
		opts.LabelDefinition = v
	}
	if v, ok := ml["mode"].(string); ok && v != "" {
		opts.Mode = v
	}
	if v, ok := ml["labelAsOf"].(string); ok && v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return opts, domain.InvalidInput("recipe.ml.labelAsOf", "RFC3339 required")
		}
		opts.LabelAsOf = t.UTC()
	}
	// Splits: explicit ml.splits wins; else a split step's ranges.
	splitSrc, _ := ml["splits"].(map[string]any)
	if splitSrc == nil {
		for _, st := range spec.Steps {
			if st["type"] == "split" {
				splitSrc = st
			}
		}
	}
	if splitSrc != nil {
		parse := func(name string) *compute.MLSplitRange {
			m, ok := splitSrc[name].(map[string]any)
			if !ok {
				return nil
			}
			st, _ := m["start"].(string)
			en, _ := m["end"].(string)
			t1, e1 := time.Parse(time.RFC3339, st)
			t2, e2 := time.Parse(time.RFC3339, en)
			if e1 != nil || e2 != nil {
				return nil
			}
			return &compute.MLSplitRange{Start: t1.UTC(), End: t2.UTC()}
		}
		opts.Train, opts.Validation, opts.Test = parse("train"), parse("validation"), parse("test")
	}
	return opts, nil
}

func rowsBySeries(rows []compute.CuratedRow) map[string][]domain.Bar {
	out := map[string][]domain.Bar{}
	for _, r := range rows {
		out[r.SeriesID] = append(out[r.SeriesID], compute.RowsToBars([]compute.CuratedRow{r})[0])
	}
	return out
}
