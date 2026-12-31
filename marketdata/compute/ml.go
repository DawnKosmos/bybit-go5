package compute

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// ML visibility contract (04 F5, v1): decision time t, feature window
// [t-featureWindow, t) using ONLY final bars with endExclusive <= t,
// label interval [t, t+horizon). No feature ever sees the future;
// label observability is bounded by LabelAsOf when set. Aggregation
// v1: last present value per field in the window (documented, versioned
// by the recipe hash — changing it changes fingerprints).

type MLSplitRange struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type MLOptions struct {
	FeatureWindow   time.Duration
	Step            time.Duration
	Horizon         time.Duration
	LabelDefinition string // "" | close-v1 | log-return-v1
	LabelAsOf       time.Time
	Mode            string // strict | simulated
	FieldIDs        []string
	Train           *MLSplitRange
	Validation      *MLSplitRange
	Test            *MLSplitRange
	Embargo         time.Duration
	RangeStart      time.Time
	RangeEnd        time.Time
}

type MLExample struct {
	SeriesID     string             `json:"seriesId"`
	DecisionTime time.Time          `json:"t"`
	FeatureStart time.Time          `json:"featureStart"`
	LabelTime    *time.Time         `json:"labelTime,omitempty"`
	Label        *string            `json:"label,omitempty"`
	Features     map[string]*string `json:"features"`
	FeatureBars  int                `json:"featureBars"`
	Split        string             `json:"split,omitempty"`
	Mode         string             `json:"mode"`
	Reason       string             `json:"reason,omitempty"` // set only for excluded
}

type MLResult struct {
	Examples   []MLExample    `json:"examples"`
	Excluded   []MLExample    `json:"excluded"`
	Counts     map[string]int `json:"counts"`
	TotalTried int            `json:"totalTried"`
}

var labelDefinitions = map[string]bool{"close-v1": true, "log-return-v1": true}

// BuildExamples emits ML examples per series over the union window.
// Splits are optional; without any split range every example is kept
// and Split stays empty. Embargo excludes examples whose decision time
// sits in [splitStart, splitStart+embargo).
func BuildExamples(barsBySeries map[string][]domain.Bar, opts MLOptions) (MLResult, error) {
	if opts.FeatureWindow <= 0 {
		return MLResult{}, fmt.Errorf("featureWindow must be > 0")
	}
	if opts.Step <= 0 {
		return MLResult{}, fmt.Errorf("step must be > 0")
	}
	if opts.Mode == "" {
		opts.Mode = "strict"
	}
	if opts.Mode != "strict" && opts.Mode != "simulated" {
		return MLResult{}, fmt.Errorf("mode must be strict|simulated")
	}
	if opts.LabelDefinition != "" {
		if !labelDefinitions[opts.LabelDefinition] {
			return MLResult{}, fmt.Errorf("unknown labelDefinition %q (v1: close-v1, log-return-v1)", opts.LabelDefinition)
		}
		if opts.Horizon <= 0 {
			return MLResult{}, fmt.Errorf("horizon must be > 0 with a labelDefinition")
		}
	}
	splits := []struct {
		name string
		rng  *MLSplitRange
	}{{"train", opts.Train}, {"validation", opts.Validation}, {"test", opts.Test}}
	var prevEnd time.Time
	anySplit := false
	for _, sp := range splits {
		if sp.rng == nil {
			continue
		}
		anySplit = true
		if !sp.rng.End.After(sp.rng.Start) {
			return MLResult{}, fmt.Errorf("split %s empty", sp.name)
		}
		if !prevEnd.IsZero() {
			if sp.rng.Start.Before(prevEnd) {
				return MLResult{}, fmt.Errorf("split %s overlaps previous split", sp.name)
			}
			// 04: gap between splits at least the horizon — otherwise
			// label intervals could bleed across the boundary.
			if sp.rng.Start.Sub(prevEnd) < opts.Horizon {
				return MLResult{}, fmt.Errorf("gap before split %s shorter than horizon", sp.name)
			}
		}
		prevEnd = sp.rng.End
	}
	if len(opts.FieldIDs) == 0 {
		opts.FieldIDs = []string{"open", "high", "low", "close", "volume", "turnover"}
	}

	res := MLResult{Examples: []MLExample{}, Excluded: []MLExample{}, Counts: map[string]int{}}
	seriesIDs := make([]string, 0, len(barsBySeries))
	for sid := range barsBySeries {
		seriesIDs = append(seriesIDs, sid)
	}
	sort.Strings(seriesIDs)
	for _, sid := range seriesIDs {
		bars := barsBySeries[sid]
		sort.Slice(bars, func(i, j int) bool { return bars[i].OpenTime.Before(bars[j].OpenTime) })
		if len(bars) == 0 {
			continue
		}
		byOpen := map[time.Time]domain.Bar{}
		for _, b := range bars {
			byOpen[b.OpenTime] = b
		}
		first := bars[0].OpenTime
		for _, cand := range bars {
			t := cand.OpenTime
			if t.Sub(first)%opts.Step != 0 {
				continue
			}
			if !opts.RangeStart.IsZero() && t.Before(opts.RangeStart) {
				continue
			}
			if !opts.RangeEnd.IsZero() && !t.Before(opts.RangeEnd) {
				continue
			}
			res.TotalTried++
			ex, reason := buildOne(sid, bars, byOpen, t, opts, splits, anySplit)
			if reason != "" {
				ex.Reason = reason
				res.Excluded = append(res.Excluded, ex)
				res.Counts[reason]++
				continue
			}
			res.Examples = append(res.Examples, ex)
			res.Counts["accepted"]++
		}
	}
	return res, nil
}

func buildOne(sid string, bars []domain.Bar, byOpen map[time.Time]domain.Bar, t time.Time, opts MLOptions, splits []struct {
	name string
	rng  *MLSplitRange
}, anySplit bool) (MLExample, string) {
	fStart := t.Add(-opts.FeatureWindow)
	ex := MLExample{
		SeriesID: sid, DecisionTime: t, FeatureStart: fStart,
		Features: map[string]*string{}, Mode: opts.Mode,
	}
	// Features: final bars fully ended by t (endExclusive <= t), window-local.
	var window []domain.Bar
	for _, b := range bars {
		// No future values (04 F5): feature bars must have ENDED by t.
		if b.OpenTime.Before(fStart) || b.EndExclusive.After(t) {
			continue
		}
		if !b.Final {
			continue
		}
		window = append(window, b)
	}
	if len(window) == 0 {
		return ex, "no-final-feature-bars"
	}
	ex.FeatureBars = len(window)
	for _, f := range opts.FieldIDs {
		var last *string
		for i := range window {
			if window[i].Presence[f] == domain.Present {
				v := barField(window[i], f)
				last = &v
			}
		}
		ex.Features[f] = last // nil = missing in window, never future-filled
	}
	// Label at t+horizon.
	labelEnd := t.Add(opts.Horizon)
	if opts.LabelDefinition != "" {
		lb, ok := byOpen[t.Add(opts.Horizon)]
		if !ok {
			return ex, "label-bar-missing"
		}
		if !lb.Final || lb.Presence["close"] != domain.Present {
			return ex, "label-not-final"
		}
		if !opts.LabelAsOf.IsZero() && lb.EndExclusive.After(opts.LabelAsOf) {
			return ex, "label-not-yet-observable"
		}
		lt := lb.OpenTime
		ex.LabelTime = &lt
		labelEnd = lb.EndExclusive
		var lv string
		if opts.LabelDefinition == "close-v1" {
			lv = lb.Close
		} else {
			lastClose := ex.Features["close"]
			if lastClose == nil {
				return ex, "label-base-missing"
			}
			fa, e1 := strconv.ParseFloat(*lastClose, 64)
			fb, e2 := strconv.ParseFloat(lb.Close, 64)
			if e1 != nil || e2 != nil || fa <= 0 || fb <= 0 {
				return ex, "label-base-missing"
			}
			lv = formatFloat18(math.Log(fb / fa))
		}
		ex.Label = &lv
	}
	if anySplit {
		name := ""
		var rng *MLSplitRange
		for _, sp := range splits {
			if sp.rng != nil && !fStart.Before(sp.rng.Start) && !labelEnd.After(sp.rng.End) {
				name, rng = sp.name, sp.rng
			}
		}
		if name == "" {
			return ex, "outside-or-crossing-split"
		}
		if opts.Embargo > 0 && t.Before(rng.Start.Add(opts.Embargo)) {
			return ex, "embargo"
		}
		ex.Split = name
	}
	return ex, ""
}
