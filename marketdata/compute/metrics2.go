package compute

import (
	"math"
	"sort"
	"strconv"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// Profile-metric helpers (04 distribution/returns), split from
// quality.go to hold the 300-line file limit without truncating logic.

func barTuple(b domain.Bar) string {
	return b.Open + "|" + b.High + "|" + b.Low + "|" + b.Close + "|" + b.Volume + "|" + b.Turnover
}

func presentValues(bars []domain.Bar, field string) []string {
	var vals []string
	for _, b := range bars {
		if b.Presence[field] == domain.Present {
			vals = append(vals, barField(b, field))
		}
	}
	sort.Slice(vals, func(i, j int) bool { return cmpDecimal(vals[i], vals[j]) < 0 })
	return vals
}

// percentile picks the nearest-rank element (ceil(p/100*n)-th, 1-based).
func percentile(sorted []string, p int) string {
	rank := (p*len(sorted) + 99) / 100
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

// LogReturns is exported for compare_get (04 source comparison).
// Consecutive means adjacent rows with both closes present and > 0.
func LogReturns(bars []domain.Bar) []float64 { return logReturns(bars) }

func logReturns(bars []domain.Bar) []float64 {
	var out []float64
	for i := 1; i < len(bars); i++ {
		a, b := bars[i-1], bars[i]
		if a.Presence["close"] != domain.Present || b.Presence["close"] != domain.Present {
			continue
		}
		fa, err1 := strconv.ParseFloat(a.Close, 64)
		fb, err2 := strconv.ParseFloat(b.Close, 64)
		if err1 != nil || err2 != nil || fa <= 0 || fb <= 0 {
			continue
		}
		out = append(out, math.Log(fb/fa))
	}
	return out
}

func sampleStdDev(xs []float64) float64 {
	mean := 0.0
	for _, x := range xs {
		mean += x
	}
	mean /= float64(len(xs))
	ss := 0.0
	for _, x := range xs {
		d := x - mean
		ss += d * d
	}
	return math.Sqrt(ss / float64(len(xs)-1))
}

func formatFloat18(v float64) string {
	s := strconv.FormatFloat(v, 'f', 18, 64)
	c, err := domain.CanonicalDecimal(s)
	if err != nil {
		return s
	}
	return c
}
