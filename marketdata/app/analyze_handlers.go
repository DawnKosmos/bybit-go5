package app

import (
	"fmt"
	"sort"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/compute"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func (s *Service) snapshotReady(op string) *domain.AppError {
	if s.Snapshot == nil {
		return domain.Unavailable(op + " (no snapshot store configured)")
	}
	return nil
}

func dayWindows(r domain.Range) []domain.Range {
	var out []domain.Range
	for d := startOfDay(r.Start); d.Before(r.End); d = d.AddDate(0, 0, 1) {
		next := d.AddDate(0, 0, 1)
		w := domain.Range{Start: d, End: next}
		if w.Start.Before(r.Start) {
			w.Start = r.Start
		}
		if w.End.After(r.End) {
			w.End = r.End
		}
		out = append(out, w)
	}
	return out
}

type qualityResult struct {
	Rows          []compute.QualityRow `json:"rows"`
	TotalEligible int                  `json:"totalEligible"`
	NextCursor    string               `json:"nextCursor,omitempty"`
}

// handleQuality implements quality_get (02/04 metric definitions).
// Publication/receipt axes are honestly unavailable for bar snapshots:
// rows carry null values with a reason instead of fabricated numbers.
func (s *Service) handleQuality(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := s.snapshotReady("quality_get"); err != nil {
		return nil, err
	}
	snap := paramString(params, "snapshotId")
	if !s.Snapshot.SnapshotExists(snap) {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "snapshot not found: " + snap}
	}
	r, aerr := paramRange(params)
	if aerr != nil {
		return nil, aerr
	}
	seriesIDs := paramStringList(params, "seriesIds")
	metricIDs := paramStringList(params, "metricIds")
	fieldIDs := paramStringList(params, "fieldIds")
	timeAxis := paramString(params, "timeAxis")
	groupBy := paramString(params, "groupBy")
	if groupBy == "" {
		groupBy = "series"
	}
	limit := paramInt(params, "limit")
	if limit == 0 {
		limit = 25
	}
	if limit > 100 {
		return nil, domain.InvalidInput("limit", "limit max 100")
	}
	binding := cursorBinding(actor.ID, snap, fmt.Sprint(seriesIDs), fmt.Sprint(metricIDs), timeAxis)
	offset := 0
	if cur := paramString(params, "cursor"); cur != "" {
		c, err := decodeCursor(cur)
		if err != nil || c.Hash != binding {
			return nil, domain.Forbidden("cursor not bound to this actor/snapshot/filter")
		}
		offset = c.Offset
	}
	var rows []compute.QualityRow
	for _, sid := range seriesIDs {
		bars, err := s.Snapshot.SnapshotBars(snap, sid, r)
		if err != nil {
			return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
		}
		listing, known := s.Snapshot.ListingStart(sid)
		windows := []domain.Range{r}
		if groupBy == "utcDay" {
			windows = dayWindows(r)
		}
		for _, w := range windows {
			if timeAxis != "" && timeAxis != "event" {
				for _, mid := range metricIDs {
					def, ok := compute.Metrics[mid]
					if !ok {
						return nil, domain.InvalidInput("metricIds", "unknown metric id: "+mid)
					}
					reason := "no publication/receipt times stored for bars"
					rows = append(rows, compute.QualityRow{
						SeriesID: sid, Window: w, MetricID: mid, MetricVersion: def.Version,
						Unit: def.Unit, Reason: &reason,
					})
				}
				continue
			}
			fields := fieldIDs
			if containsMetric(metricIDs, "field-missing") && len(fields) > 1 {
				// One row per requested field so missing/null reasons stay per-field.
				for _, f := range fields {
					one, err := compute.ComputeQuality(bars, w, listing, known, []string{"field-missing"}, []string{f}, nil)
					if err != nil {
						return nil, domain.InvalidInput("metricIds", err.Error())
					}
					for i := range one {
						one[i].SeriesID = sid
					}
					rows = append(rows, one...)
				}
				rest := removeMetric(metricIDs, "field-missing")
				if len(rest) > 0 {
					got, err := compute.ComputeQuality(bars, w, listing, known, rest, fields, nil)
					if err != nil {
						return nil, domain.InvalidInput("metricIds", err.Error())
					}
					for i := range got {
						got[i].SeriesID = sid
					}
					rows = append(rows, got...)
				}
				continue
			}
			got, err := compute.ComputeQuality(bars, w, listing, known, metricIDs, fields, nil)
			if err != nil {
				return nil, domain.InvalidInput("metricIds", err.Error())
			}
			for i := range got {
				got[i].SeriesID = sid
			}
			rows = append(rows, got...)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].SeriesID != rows[j].SeriesID {
			return rows[i].SeriesID < rows[j].SeriesID
		}
		if !rows[i].Window.Start.Equal(rows[j].Window.Start) {
			return rows[i].Window.Start.Before(rows[j].Window.Start)
		}
		return rows[i].MetricID < rows[j].MetricID
	})
	total := len(rows)
	res := qualityResult{Rows: []compute.QualityRow{}, TotalEligible: total}
	if offset < total {
		endIdx := offset + int(limit)
		if endIdx > total {
			endIdx = total
		}
		res.Rows = rows[offset:endIdx]
		if endIdx < total {
			res.NextCursor = encodeCursor(endIdx, binding)
		}
	}
	return res, nil
}

func containsMetric(ids []string, id string) bool {
	for _, m := range ids {
		if m == id {
			return true
		}
	}
	return false
}

func removeMetric(ids []string, drop string) []string {
	out := ids[:0]
	for _, id := range ids {
		if id != drop {
			out = append(out, id)
		}
	}
	return out
}

var _ = time.Now
