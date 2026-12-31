package compute

import (
	"fmt"
	"time"
)

// --- step parameter helpers (09: exactly its parameters, no free code) ---

func stepFields(raw map[string]any) ([]string, error) {
	v, ok := raw["fieldIds"].([]any)
	if !ok || len(v) == 0 || len(v) > 12 {
		return nil, fmt.Errorf("fieldIds must list 1-12 fields")
	}
	out := make([]string, 0, len(v))
	for _, e := range v {
		s, ok := e.(string)
		if !ok || s == "" {
			return nil, fmt.Errorf("fieldIds entries must be strings")
		}
		out = append(out, s)
	}
	return out, nil
}

func stepInt(raw map[string]any, name string, required bool) (int64, error) {
	v, ok := raw[name]
	if !ok {
		if required {
			return 0, fmt.Errorf("%s required", name)
		}
		return 0, nil
	}
	switch n := v.(type) {
	case float64:
		return int64(n), nil
	case json_Number:
		return n.Int64()
	}
	return 0, fmt.Errorf("%s must be an integer", name)
}

// json_Number is satisfied by json.Number without importing encoding/json
// in this file's logic paths; declared here to keep stepInt total.
type json_Number interface{ Int64() (int64, error) }

func stepString(raw map[string]any, name string, required bool) (string, error) {
	v, ok := raw[name]
	if !ok || v == nil {
		if required {
			return "", fmt.Errorf("%s required", name)
		}
		return "", nil
	}
	s, ok := v.(string)
	if !ok || s == "" {
		return "", fmt.Errorf("%s must be a non-empty string", name)
	}
	return s, nil
}

// ValidateSteps checks the 09 v1 step vocabulary before any execution:
// known types with exactly their parameters, no free functions.
func ValidateSteps(steps []map[string]any) error {
	if len(steps) == 0 {
		return fmt.Errorf("recipe steps must not be empty")
	}
	knownParams := map[string][]string{
		"project":     {"fieldIds"},
		"resample":    {"raster"},
		"asOfJoin":    {"otherSnapshotId", "fieldIds", "toleranceMs"},
		"pastImpute":  {"fieldIds", "maxAgeMs"},
		"indicator":   {"id", "version", "parameters"},
		"qualityGate": {"minCoverage", "requiredFieldIds"},
		"split":       {"train", "validation", "test", "horizonMs", "embargoMs"},
		"scale":       {"trainingFit", "fieldIds"},
	}
	for i, raw := range steps {
		typ, _ := raw["type"].(string)
		allowed, ok := knownParams[typ]
		if !ok {
			return fmt.Errorf("step %d: unknown type %q", i, typ)
		}
		allow := map[string]bool{"type": true}
		for _, p := range allowed {
			allow[p] = true
		}
		for k := range raw {
			if !allow[k] {
				return fmt.Errorf("step %d (%s): unknown parameter %q", i, typ, k)
			}
		}
		switch typ {
		case "project", "pastImpute":
			if _, err := stepFields(raw); err != nil {
				return fmt.Errorf("step %d (%s): %w", i, typ, err)
			}
		case "asOfJoin":
			if _, err := stepFields(raw); err != nil {
				return fmt.Errorf("step %d (asOfJoin): %w", i, err)
			}
			if _, err := stepString(raw, "otherSnapshotId", true); err != nil {
				return fmt.Errorf("step %d (asOfJoin): %w", i, err)
			}
			if _, err := stepInt(raw, "toleranceMs", true); err != nil {
				return fmt.Errorf("step %d (asOfJoin): %w", i, err)
			}
		case "resample":
			r, err := stepString(raw, "raster", true)
			if err != nil {
				return fmt.Errorf("step %d (resample): %w", i, err)
			}
			if _, err := ParseRaster(r); err != nil {
				return fmt.Errorf("step %d (resample): %w", i, err)
			}
		case "indicator":
			id, err := stepString(raw, "id", true)
			if err != nil {
				return fmt.Errorf("step %d (indicator): %w", i, err)
			}
			if id != SMAID {
				return fmt.Errorf("step %d (indicator): unsupported indicator %q (v1: sma)", i, id)
			}
			ver, err := stepInt(raw, "version", true)
			if err != nil || ver != SMAVersion {
				return fmt.Errorf("step %d (indicator): version must be %d", i, SMAVersion)
			}
			params, _ := raw["parameters"].(map[string]any)
			if params == nil {
				return fmt.Errorf("step %d (indicator): parameters object required", i)
			}
		case "split":
			if err := validateSplitParams(raw); err != nil {
				return fmt.Errorf("step %d (split): %w", i, err)
			}
		case "scale":
			if _, err := stepFields(raw); err != nil {
				return fmt.Errorf("step %d (scale): %w", i, err)
			}
			tf, ok := raw["trainingFit"].(bool)
			if !ok || !tf {
				// WHY: fitting on validation/test would leak future
				// information into features (04 ML contract).
				return fmt.Errorf("step %d (scale): trainingFit must be true", i)
			}
		}
	}
	return nil
}

type splitRange struct {
	Start, End time.Time
}

func parseSplitRange(raw map[string]any, name string) (splitRange, bool, error) {
	v, ok := raw[name]
	if !ok || v == nil {
		return splitRange{}, false, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return splitRange{}, false, fmt.Errorf("%s must be an object", name)
	}
	s1, err1 := stepString(m, "start", true)
	s2, err2 := stepString(m, "end", true)
	if err1 != nil || err2 != nil {
		return splitRange{}, false, fmt.Errorf("%s needs start and end", name)
	}
	st, e1 := time.Parse(time.RFC3339, s1)
	en, e2 := time.Parse(time.RFC3339, s2)
	if e1 != nil || e2 != nil || !en.After(st) {
		return splitRange{}, false, fmt.Errorf("%s has invalid range", name)
	}
	return splitRange{Start: st.UTC(), End: en.UTC()}, true, nil
}

func validateSplitParams(raw map[string]any) error {
	names := []string{"train", "validation", "test"}
	var prev *splitRange
	anySet := false
	for _, n := range names {
		r, set, err := parseSplitRange(raw, n)
		if err != nil {
			return err
		}
		if !set {
			continue
		}
		anySet = true
		if prev != nil && r.Start.Before(prev.End) {
			return fmt.Errorf("split ranges must be disjoint and ordered")
		}
		cp := r
		prev = &cp
	}
	if !anySet {
		return fmt.Errorf("at least one split range required")
	}
	if _, err := stepInt(raw, "horizonMs", false); err != nil {
		return err
	}
	if _, err := stepInt(raw, "embargoMs", false); err != nil {
		return err
	}
	return nil
}
