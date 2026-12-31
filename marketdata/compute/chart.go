package compute

import (
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// ParseRaster parses the v1 raster subset PT<n>M, PT<n>H, P<n>D (03).
// WHY a subset: chart/sma/curation must agree on bucket alignment;
// exotic ISO forms stay INVALID_INPUT until a versioned contract adds them.
func ParseRaster(s string) (time.Duration, error) {
	num := func(part string) (int64, error) {
		n, err := strconv.ParseInt(part, 10, 64)
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("invalid raster %q", s)
		}
		return n, nil
	}
	switch {
	case strings.HasPrefix(s, "PT") && strings.HasSuffix(s, "M"):
		n, err := num(s[2 : len(s)-1])
		return time.Duration(n) * time.Minute, err
	case strings.HasPrefix(s, "PT") && strings.HasSuffix(s, "H"):
		n, err := num(s[2 : len(s)-1])
		return time.Duration(n) * time.Hour, err
	case strings.HasPrefix(s, "P") && strings.HasSuffix(s, "D"):
		n, err := num(s[1 : len(s)-1])
		return time.Duration(n) * 24 * time.Hour, err
	}
	return 0, fmt.Errorf("invalid raster %q (PT<n>M|PT<n>H|P<n>D)", s)
}

// FormatRaster is the canonical inverse of ParseRaster.
func FormatRaster(d time.Duration) string {
	switch {
	case d%(24*time.Hour) == 0:
		return fmt.Sprintf("P%dD", int64(d/(24*time.Hour)))
	case d%time.Hour == 0:
		return fmt.Sprintf("PT%dH", int64(d/time.Hour))
	default:
		return fmt.Sprintf("PT%dM", int64(d/time.Minute))
	}
}

// CoarserRaster doubles d until the bucket count over [start,end) fits
// budget. WHY doubling: 04 requires a narrower suggestion on LIMIT,
// never silent switching by the server — the caller asks again.
func CoarserRaster(d time.Duration, start, end time.Time, budget int) time.Duration {
	for bucketsIn(start, end, d) > budget && d < 24*365*time.Hour {
		d *= 2
	}
	return d
}

func bucketsIn(start, end time.Time, raster time.Duration) int {
	if !end.After(start) {
		return 0
	}
	return int(end.Sub(start)/raster) + 1
}

// BucketStart floors t to the UTC raster grid (epoch-aligned).
func BucketStart(t time.Time, raster time.Duration) time.Time {
	secs := int64(raster / time.Second)
	return time.Unix(t.Unix()/secs*secs, 0).UTC()
}

// Bucket is one aggregated raster cell (04 resampling rule).
type Bucket struct {
	Start    time.Time
	End      time.Time
	Bar      domain.Bar
	Bars     int  // contributing source bars
	Expected int  // source slots in a full bucket; 0 if unknown
	Partial  bool // fewer bars than expected
	Final    bool // all contributing bars final and not partial
}

// AggregateBars buckets bars to raster: first Open, max High, min Low,
// last Close, sums for Volume/Turnover only when every contributing bar
// carries the field present (a partial sum would fabricate a value).
// Bars must be sorted by OpenTime; window filtering is the caller's job.
func AggregateBars(bars []domain.Bar, raster time.Duration) ([]Bucket, error) {
	if len(bars) == 0 {
		return nil, nil
	}
	iv := bars[0].EndExclusive.Sub(bars[0].OpenTime)
	if iv <= 0 {
		return nil, fmt.Errorf("bar interval unknown for series %s", bars[0].SeriesID)
	}
	for _, b := range bars[1:] {
		if b.EndExclusive.Sub(b.OpenTime) != iv {
			return nil, fmt.Errorf("mixed bar intervals in series %s", b.SeriesID)
		}
	}
	if raster < iv {
		return nil, fmt.Errorf("raster %s finer than bar interval %s", FormatRaster(raster), iv)
	}
	if raster%iv != 0 {
		return nil, fmt.Errorf("raster %s is not a multiple of bar interval %s", FormatRaster(raster), iv)
	}
	expected := int(raster / iv)
	groups := map[time.Time][]domain.Bar{}
	var starts []time.Time
	for _, b := range bars {
		st := BucketStart(b.OpenTime, raster)
		if _, ok := groups[st]; !ok {
			starts = append(starts, st)
		}
		groups[st] = append(groups[st], b)
	}
	sort.Slice(starts, func(i, j int) bool { return starts[i].Before(starts[j]) })
	out := make([]Bucket, 0, len(starts))
	for _, st := range starts {
		members := groups[st]
		sort.Slice(members, func(i, j int) bool { return members[i].OpenTime.Before(members[j].OpenTime) })
		agg, err := aggregateGroup(members)
		if err != nil {
			return nil, err
		}
		agg.OpenTime = st
		agg.EndExclusive = st.Add(raster)
		partial := len(members) < expected
		final := !partial
		for _, m := range members {
			if !m.Final {
				final = false
			}
		}
		agg.Final = final
		out = append(out, Bucket{Start: st, End: st.Add(raster), Bar: agg, Bars: len(members), Expected: expected, Partial: partial, Final: final})
	}
	return out, nil
}

func aggregateGroup(members []domain.Bar) (domain.Bar, error) {
	agg := domain.Bar{SeriesID: members[0].SeriesID, Presence: map[string]domain.Presence{}}
	var firstOpen, lastClose, maxHigh, minLow string
	allFinal := true
	sums := map[string]*big.Rat{}
	sumOK := map[string]bool{"volume": true, "turnover": true}
	for _, f := range []string{"volume", "turnover"} {
		sums[f] = new(big.Rat)
	}
	for _, m := range members {
		if !m.Final {
			allFinal = false
		}
		if firstOpen == "" && m.Presence["open"] == domain.Present {
			firstOpen = m.Open
		}
		if m.Presence["close"] == domain.Present {
			lastClose = m.Close
		}
		if m.Presence["high"] == domain.Present && (maxHigh == "" || cmpDecimal(m.High, maxHigh) > 0) {
			maxHigh = m.High
		}
		if m.Presence["low"] == domain.Present && (minLow == "" || cmpDecimal(m.Low, minLow) < 0) {
			minLow = m.Low
		}
		for _, f := range []string{"volume", "turnover"} {
			v := barField(m, f)
			if m.Presence[f] != domain.Present {
				sumOK[f] = false
				continue
			}
			r, ok := parseRat(v)
			if !ok {
				return agg, fmt.Errorf("field %s not numeric: %q", f, v)
			}
			sums[f].Add(sums[f], r)
		}
	}
	set := func(field, v string) {
		if v == "" {
			agg.Presence[field] = domain.Missing
			return
		}
		agg.Presence[field] = domain.Present
		switch field {
		case "open":
			agg.Open = v
		case "high":
			agg.High = v
		case "low":
			agg.Low = v
		case "close":
			agg.Close = v
		case "volume":
			agg.Volume = v
		case "turnover":
			agg.Turnover = v
		}
	}
	set("open", firstOpen)
	set("high", maxHigh)
	set("low", minLow)
	set("close", lastClose)
	for _, f := range []string{"volume", "turnover"} {
		if !sumOK[f] {
			agg.Presence[f] = domain.Missing
			continue
		}
		s, err := ratToDecimalExact(sums[f])
		if err != nil {
			return agg, err
		}
		set(f, s)
	}
	agg.Final = allFinal
	agg.InstrumentVersion = members[0].InstrumentVersion
	return agg, nil
}

// cmpDecimal compares two canonical decimals; callers only pass values
// already validated canonical upstream, so the error cannot occur.
func cmpDecimal(a, b string) int {
	c, _ := domain.CompareDecimal(a, b)
	return c
}

func barField(b domain.Bar, field string) string {
	switch field {
	case "open":
		return b.Open
	case "high":
		return b.High
	case "low":
		return b.Low
	case "close":
		return b.Close
	case "volume":
		return b.Volume
	case "turnover":
		return b.Turnover
	}
	return ""
}

// GapStarts lists raster bucket starts between the first and last bucket
// that carry no bar (04 gap mask). Buckets outside the data span are the
// caller's range concern, not invented gaps.
func GapStarts(buckets []Bucket, raster time.Duration) []time.Time {
	if len(buckets) < 2 {
		return nil
	}
	have := map[time.Time]bool{}
	for _, b := range buckets {
		have[b.Start] = true
	}
	var gaps []time.Time
	for st := buckets[0].Start.Add(raster); st.Before(buckets[len(buckets)-1].Start); st = st.Add(raster) {
		if !have[st] {
			gaps = append(gaps, st)
		}
	}
	return gaps
}
