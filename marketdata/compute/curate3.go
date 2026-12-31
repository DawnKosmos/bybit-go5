package compute

import (
	"fmt"
	"math/big"
	"strconv"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// Curation step implementations (resample/indicator/split/scale),
// split from curate2.go for the 300-line limit.

func stepResample(rows []CuratedRow, raw map[string]any) ([]CuratedRow, int, int, error) {
	rasterStr, err := stepString(raw, "raster", true)
	if err != nil {
		return rows, 0, 0, err
	}
	raster, err := ParseRaster(rasterStr)
	if err != nil {
		return rows, 0, 0, err
	}
	bySeries := map[string][]domain.Bar{}
	for _, r := range rows {
		bySeries[r.SeriesID] = append(bySeries[r.SeriesID], r.toBar())
	}
	affected := 0
	out := []CuratedRow{}
	for sid, bars := range bySeries {
		buckets, err := AggregateBars(bars, raster)
		if err != nil {
			return rows, 0, 0, err
		}
		affected += len(buckets)
		// Derived fields do not survive resampling (documented v1).
		for _, bk := range buckets {
			row := barToRow(bk.Bar)
			row.SeriesID = sid
			out = append(out, row)
		}
	}
	return out, affected, 0, nil
}

func (r CuratedRow) toBar() domain.Bar { return RowsToBars([]CuratedRow{r})[0] }

func barToRow(b domain.Bar) CuratedRow { return BarsToRows([]domain.Bar{b})[0] }

func stepIndicator(rows []CuratedRow, raw map[string]any) ([]CuratedRow, int, error) {
	params, _ := raw["parameters"].(map[string]any)
	period := int64(20)
	if v, ok := params["period"]; ok {
		switch n := v.(type) {
		case float64:
			period = int64(n)
		default:
			return rows, 0, fmt.Errorf("indicator period must be an integer")
		}
	}
	if period < SMAMin || period > SMAMax {
		return rows, 0, fmt.Errorf("sma period %d out of range [%d,%d]", period, SMAMin, SMAMax)
	}
	field := SMAID + strconv.Itoa(int(period))
	affected := 0
	// Per-series contiguous final-close runs, same rule as ComputeSMA.
	series := ""
	var run []*big.Rat
	for i := range rows {
		r := &rows[i]
		if r.SeriesID != series {
			series, run = r.SeriesID, nil
		}
		if r.Presence["close"] != domain.Present || !r.Final {
			run = nil
			continue
		}
		if i > 0 && rows[i-1].SeriesID == r.SeriesID && !r.OpenTime.Equal(rows[i-1].EndExclusive) {
			run = nil
		}
		v, ok := parseRat(r.Values["close"])
		if !ok {
			return rows, 0, fmt.Errorf("close not numeric in %s", r.ID())
		}
		run = append(run, v)
		if len(run) > int(period) {
			run = run[1:]
		}
		if len(run) == int(period) {
			sum := new(big.Rat)
			for _, x := range run {
				sum.Add(sum, x)
			}
			mean := new(big.Rat).Quo(sum, big.NewRat(period, 1))
			s, err := ratToDecimal18(mean)
			if err != nil {
				return rows, 0, err
			}
			if r.Values == nil {
				r.Values = map[string]string{}
			}
			r.Values[field] = s
			r.Presence[field] = domain.Present
			affected++
		}
	}
	return rows, affected, nil
}

func stepSplit(rows []CuratedRow, raw map[string]any, rep *CurationReport) ([]CuratedRow, int, int, error) {
	horizonMs, _ := stepInt(raw, "horizonMs", false)
	embargoMs, _ := stepInt(raw, "embargoMs", false)
	horizon := time.Duration(horizonMs) * time.Millisecond
	embargo := time.Duration(embargoMs) * time.Millisecond
	ranges := map[string]splitRange{}
	for _, n := range []string{"train", "validation", "test"} {
		if r, set, err := parseSplitRange(raw, n); err != nil {
			return rows, 0, 0, err
		} else if set {
			ranges[n] = r
		}
	}
	out := rows[:0]
	assigned, excluded := 0, 0
	for _, r := range rows {
		name := ""
		var rg splitRange
		for _, n := range []string{"train", "validation", "test"} {
			if v, ok := ranges[n]; ok && !r.OpenTime.Before(v.Start) && r.OpenTime.Before(v.End) {
				name, rg = n, v
			}
		}
		if name == "" {
			rep.Exclusions["outside-splits"]++
			excluded++
			continue
		}
		// Row span and label horizon must lie fully inside the split;
		// the embargo zone right after the split start is excluded too.
		if r.EndExclusive.After(rg.End) || r.OpenTime.Add(horizon).After(rg.End) {
			rep.Exclusions["split-crossing"]++
			excluded++
			continue
		}
		if embargo > 0 && r.OpenTime.Before(rg.Start.Add(embargo)) {
			rep.Exclusions["embargo"]++
			excluded++
			continue
		}
		r.Split = name
		out = append(out, r)
		assigned++
	}
	return out, assigned, excluded, nil
}

func stepScale(rows []CuratedRow, raw map[string]any, rep *CurationReport) ([]CuratedRow, int, error) {
	fields, err := stepFields(raw)
	if err != nil {
		return rows, 0, err
	}
	tf, _ := raw["trainingFit"].(bool)
	if !tf {
		return rows, 0, fmt.Errorf("trainingFit must be true")
	}
	if rep.ScaleParams == nil {
		rep.ScaleParams = map[string]ScaleParam{}
	}
	affected := 0
	for _, f := range fields {
		var xs []float64
		for _, r := range rows {
			if r.Split == "train" && r.Presence[f] == domain.Present {
				if v, err := strconv.ParseFloat(r.Values[f], 64); err == nil {
					xs = append(xs, v)
				}
			}
		}
		if len(xs) < 2 {
			return rows, 0, fmt.Errorf("scale: fewer than 2 training values for %s", f)
		}
		mean := 0.0
		for _, x := range xs {
			mean += x
		}
		mean /= float64(len(xs))
		std := sampleStdDev(xs)
		rep.ScaleParams[f] = ScaleParam{Mean: formatFloat18(mean), Std: formatFloat18(std)}
		for i := range rows {
			r := &rows[i]
			if r.Presence[f] != domain.Present {
				continue
			}
			x, err := strconv.ParseFloat(r.Values[f], 64)
			if err != nil {
				continue
			}
			z := 0.0
			if std > 0 {
				z = (x - mean) / std
			}
			r.Values[f] = formatFloat18(z)
			affected++
		}
	}
	return rows, affected, nil
}
