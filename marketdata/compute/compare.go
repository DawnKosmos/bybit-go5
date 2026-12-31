package compute

import (
	"fmt"
	"math"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// SubDecimal returns a-b exactly (both canonical decimals; 04 compare).
func SubDecimal(a, b string) (string, error) {
	ra, ok1 := parseRat(a)
	rb, ok2 := parseRat(b)
	if !ok1 || !ok2 {
		return "", fmt.Errorf("not a numeric decimal: %q %q", a, b)
	}
	return ratToDecimalExact(ra.Sub(ra, rb))
}

// LogReturnAt maps each bar's OpenTime to the log return ending there
// (close[t]/close[t-1], consecutive present positive closes only).
func LogReturnAt(bars []domain.Bar) map[time.Time]float64 {
	out := map[time.Time]float64{}
	for i := 1; i < len(bars); i++ {
		a, b := bars[i-1], bars[i]
		if a.Presence["close"] != domain.Present || b.Presence["close"] != domain.Present {
			continue
		}
		fa, ok1 := parseRat(a.Close)
		fb, ok2 := parseRat(b.Close)
		if !ok1 || !ok2 || fa.Sign() <= 0 || fb.Sign() <= 0 {
			continue
		}
		af, _ := fa.Float64()
		bf, _ := fb.Float64()
		out[b.OpenTime] = math.Log(bf / af)
	}
	return out
}

// PearsonReturns correlates paired log returns at identical times
// (04 source comparison): null at n<2 or a constant series.
func PearsonReturns(a, b map[time.Time]float64) (value *string, n int, reason string) {
	var xs, ys []float64
	for t, x := range a {
		if y, ok := b[t]; ok {
			xs, ys = append(xs, x), append(ys, y)
			n++
		}
	}
	if n < 2 {
		return nil, n, "fewer than 2 paired returns"
	}
	mx, my := 0.0, 0.0
	for i := range xs {
		mx += xs[i]
		my += ys[i]
	}
	mx /= float64(n)
	my /= float64(n)
	sxy, sxx, syy := 0.0, 0.0, 0.0
	for i := range xs {
		dx, dy := xs[i]-mx, ys[i]-my
		sxy += dx * dy
		sxx += dx * dx
		syy += dy * dy
	}
	if sxx == 0 || syy == 0 {
		return nil, n, "constant return series"
	}
	v := formatFloat18(sxy / math.Sqrt(sxx*syy))
	return &v, n, ""
}
