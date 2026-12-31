package compute

import (
	"fmt"
	"math/big"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// SMAParams is the v1 parameter schema of indicator sma/1 (03/04).
type SMAParams struct {
	Period int
}

const (
	SMAID      = "sma"
	SMAVersion = 1
	SMAMin     = 2
	SMAMax     = 500
)

// SMAPoint is one indicator output cell; Time is the END of the last
// candle used (04: Ausgabezeit Kerzenende), Value nil during warm-up/gaps.
type SMAPoint struct {
	Time   time.Time
	Value  *string
	Reason *string
}

// ComputeSMA evaluates SMA(period) over bucket closes. Only a run of
// `period` contiguous, final buckets with present closes counts; after
// a gap or a non-final/missing close the run restarts (04). Buckets
// before the requested window may be passed in for warm-up and are
// reported too — the caller slices output to its window.
func ComputeSMA(buckets []Bucket, period int) ([]SMAPoint, error) {
	if period < SMAMin || period > SMAMax {
		return nil, fmt.Errorf("sma period %d out of range [%d,%d]", period, SMAMin, SMAMax)
	}
	out := make([]SMAPoint, 0, len(buckets))
	run := []*big.Rat{}
	for i, bk := range buckets {
		valid := bk.Bar.Presence["close"] == domain.Present && bk.Bar.Final
		if i > 0 && !bk.Start.Equal(buckets[i-1].End) {
			valid = false // bucket gap: contiguity broken
		}
		if !valid {
			if bk.Bar.Presence["close"] != domain.Present {
				out = append(out, SMAPoint{Time: bk.End, Reason: strptr("close missing")})
			} else if !bk.Bar.Final {
				out = append(out, SMAPoint{Time: bk.End, Reason: strptr("bucket not final")})
			} else {
				out = append(out, SMAPoint{Time: bk.End, Reason: strptr("gap")})
			}
			run = run[:0]
			continue
		}
		r, ok := parseRat(bk.Bar.Close)
		if !ok {
			return nil, fmt.Errorf("close not numeric: %q", bk.Bar.Close)
		}
		run = append(run, r)
		if len(run) > period {
			run = run[1:]
		}
		if len(run) < period {
			out = append(out, SMAPoint{Time: bk.End, Reason: strptr("warmup")})
			continue
		}
		sum := new(big.Rat)
		for _, v := range run {
			sum.Add(sum, v)
		}
		mean := new(big.Rat).Quo(sum, big.NewRat(int64(period), 1))
		s, err := ratToDecimal18(mean)
		if err != nil {
			return nil, err
		}
		out = append(out, SMAPoint{Time: bk.End, Value: &s})
	}
	return out, nil
}
