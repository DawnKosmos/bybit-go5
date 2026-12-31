package domain

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// WHY: Halb offene UTC-Bereiche [start,end) und RFC3339 mit Z (02-daten.md).
// Offsets wie +00:00 werden abgelehnt, damit keine lokale Zeit-/DST-Rechnung
// in den Vertrag rutscht; intern zaehlen int64-Nanosekunden mit Bereich.
func ParseUTC(s string) (time.Time, error) {
	if !strings.HasSuffix(s, "Z") {
		return time.Time{}, InvalidInput("time", "timestamp must be UTC RFC3339 ending in Z: "+s)
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, InvalidInput("time", "invalid RFC3339 timestamp: "+s)
	}
	return t.UTC(), nil
}

func FormatUTC(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.999999999Z")
}

// Range is a half-open UTC interval [Start, End). Start < End always.
type Range struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

func (r Range) Validate() error {
	if r.Start.IsZero() || r.End.IsZero() {
		return InvalidInput("range", "range start and end are required")
	}
	if !r.Start.Before(r.End) {
		return InvalidInput("range", "range start must be before end")
	}
	return nil
}

func (r Range) Overlaps(o Range) bool {
	return r.Start.Before(o.End) && o.Start.Before(r.End)
}

// Interval is a calendar raster. WHY: "1m" (Bybit-API-Notation) ist im
// Domain-Vertrag ungueltig; nur ISO-8601-Dauern wie PT1M/P1M sind gueltig.
type Interval string

const (
	IntervalPT1M Interval = "PT1M"
	IntervalPT1H Interval = "PT1H"
	IntervalP1D  Interval = "P1D"
	IntervalP1W  Interval = "P1W"
	IntervalP1M  Interval = "P1M"
)

var intervalRE = regexp.MustCompile(`^P(?:(\d+)W|(\d+)D|(\d+)M|T(\d+)M|T(\d+)H)$`)

// ParseInterval accepts PT1M, PT1H, P#D, P#W, P#M with positive count.
func ParseInterval(s string) (Interval, error) {
	m := intervalRE.FindStringSubmatch(s)
	if m == nil {
		return "", InvalidInput("interval", "invalid ISO-8601 interval: "+s)
	}
	for _, g := range m[1:] {
		if g == "" {
			continue
		}
		n, err := strconv.Atoi(g)
		if err != nil || n <= 0 {
			return "", InvalidInput("interval", "interval count must be positive: "+s)
		}
	}
	return Interval(s), nil
}

// IsMinuteAligned reports whether t sits on a PT1M boundary (sekunden- und
// nanosekundenfrei). WHY: Unausgerichtete Bar-Grenzen sind abzulehnen (02).
func IsMinuteAligned(t time.Time) bool {
	return t.Second() == 0 && t.Nanosecond() == 0
}

// AddInterval advances t by one interval. Calendar units (P1M/P1W) use UTC
// calendar arithmetic; sub-day units use fixed durations.
func AddInterval(t time.Time, iv Interval) (time.Time, error) {
	s := string(iv)
	m := intervalRE.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, InvalidInput("interval", "invalid interval: "+s)
	}
	num := func(g string) int { n, _ := strconv.Atoi(g); return n }
	switch {
	case m[1] != "": // weeks
		return t.AddDate(0, 0, 7*num(m[1])), nil
	case m[2] != "": // days (UTC: no DST)
		return t.AddDate(0, 0, num(m[2])), nil
	case m[3] != "": // calendar months
		return t.AddDate(0, num(m[3]), 0), nil
	case m[4] != "": // minutes
		return t.Add(time.Duration(num(m[4])) * time.Minute), nil
	case m[5] != "": // hours
		return t.Add(time.Duration(num(m[5])) * time.Hour), nil
	}
	return time.Time{}, fmt.Errorf("unreachable interval %q", s)
}

// NanosInRange guards int64 nanosecond overflow outside 1678..2262.
func NanosInRange(t time.Time) bool {
	y := t.Year()
	return y >= 1678 && y <= 2261
}
