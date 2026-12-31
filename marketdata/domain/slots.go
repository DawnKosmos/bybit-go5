package domain

import "time"

// SlotReport is the expected-vs-observed accounting of 02 (Testorakel).
// WHY separate reasons: an unknown denominator must yield a null quote
// with a reason, never a fabricated percentage (04 metrics).
type SlotReport struct {
	Expected      int     `json:"expected"`
	Observed      int     `json:"observedUnique"`
	Duplicates    int     `json:"duplicates"`
	Gaps          []Range `json:"gaps,omitempty"`
	Coverage      *string `json:"coverage,omitempty"` // exact decimal ratio or nil
	DenominatorOK bool    `json:"denominatorOk"`
	Reason        string  `json:"reason,omitempty"`
}

// ExpectedMinuteSlots counts PT1M slots in [start,end) intersected with
// the listing epoch [listingStart, listingEnd). Unknown listing start
// (zero) yields denominatorOK=false.
func ExpectedMinuteSlots(r Range, listingStart, listingEnd time.Time) (int, bool) {
	if listingStart.IsZero() {
		return 0, false
	}
	start := r.Start
	if listingStart.After(start) {
		start = listingStart
	}
	end := r.End
	if !listingEnd.IsZero() && listingEnd.Before(end) {
		end = listingEnd
	}
	if !start.Before(end) {
		return 0, true
	}
	return int(end.Sub(start) / time.Minute), true
}

// CheckSlots compares observed bar open times (any order, duplicates
// allowed) against the expected minute grid of r.
func CheckSlots(r Range, listingStart, listingEnd time.Time, observed []time.Time) SlotReport {
	expected, denomOK := ExpectedMinuteSlots(r, listingStart, listingEnd)
	rep := SlotReport{Expected: expected, DenominatorOK: denomOK}
	if !denomOK {
		rep.Reason = "unknown listing epoch: denominator unclear"
		return rep
	}
	seen := map[time.Time]bool{}
	for _, t := range observed {
		tt := t.UTC()
		if tt.Before(r.Start) || !tt.Before(r.End) {
			continue // out-of-request overhang stays raw, never counts (02)
		}
		if seen[tt] {
			rep.Duplicates++
			continue
		}
		seen[tt] = true
		rep.Observed++
	}
	// Gap runs over the expected grid.
	gridStart := r.Start
	if listingStart.After(gridStart) {
		gridStart = listingStart
	}
	gridEnd := r.End
	if !listingEnd.IsZero() && listingEnd.Before(gridEnd) {
		gridEnd = listingEnd
	}
	for t := gridStart; t.Before(gridEnd); t = t.Add(time.Minute) {
		if seen[t] {
			continue
		}
		gapEnd := t.Add(time.Minute)
		if n := len(rep.Gaps); n > 0 && rep.Gaps[n-1].End.Equal(t) {
			rep.Gaps[n-1].End = gapEnd
		} else {
			rep.Gaps = append(rep.Gaps, Range{Start: t, End: gapEnd})
		}
	}
	if expected > 0 {
		cov, err := CanonicalDecimal(ratioString(rep.Observed, expected))
		if err == nil {
			rep.Coverage = &cov
		}
	}
	return rep
}

func ratioString(num, den int) string {
	// Exact decimal via integer scaling to 10 digits, then canonicalised
	// by the caller. Never binary float (04 metric rule).
	const scale = 10000000000
	scaled := int64(num) * scale / int64(den)
	s := itoa(scaled)
	for len(s) < 11 {
		s = "0" + s
	}
	return s[:len(s)-10] + "." + s[len(s)-10:]
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
