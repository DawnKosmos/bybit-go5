package app

import (
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// Window filters for chart/indicator masks (split for the 300-line limit).

func filterPoints(pts []chartPoint, r domain.Range) []chartPoint {
	out := []chartPoint{}
	for _, p := range pts {
		t, err := time.Parse(time.RFC3339, p.Time)
		if err == nil && !t.Before(r.Start) && t.Before(r.End) {
			out = append(out, p)
		}
	}
	return out
}

func filterTimes(times []string, r domain.Range) []string {
	out := []string{}
	for _, s := range times {
		t, err := time.Parse(time.RFC3339, s)
		if err == nil && !t.Before(r.Start) && t.Before(r.End) {
			out = append(out, s)
		}
	}
	return out
}
