package app

import (
	"fmt"
	"sort"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

type sampleRow struct {
	RowID       string          `json:"rowId"`
	Values      map[string]any  `json:"values"`
	MissingMask map[string]bool `json:"missingMask"`
	NullMask    map[string]bool `json:"nullMask"`
	RevisionID  string          `json:"revisionId"`
}

type sampleResult struct {
	Rows          []sampleRow `json:"rows"`
	TotalEligible int         `json:"totalEligible"`
	NextCursor    string      `json:"nextCursor,omitempty"`
	Reason        string      `json:"reason,omitempty"`
}

// handleSample implements sample_get (04 limits): explicit rows only,
// never the whole stock, cursor bound to actor/snapshot/filter.
func (s *Service) handleSample(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := s.snapshotReady("sample_get"); err != nil {
		return nil, err
	}
	snap := paramString(params, "snapshotId")
	seriesID := paramString(params, "seriesId")
	if !s.Snapshot.SnapshotExists(snap) {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "snapshot not found: " + snap}
	}
	r, aerr := paramRange(params)
	if aerr != nil {
		return nil, aerr
	}
	fieldIDs := paramStringList(params, "fieldIds")
	if len(fieldIDs) == 0 || len(fieldIDs) > 12 {
		return nil, domain.InvalidInput("fieldIds", "1-12 fieldIds required")
	}
	count := paramInt(params, "count")
	if count == 0 {
		count = 5
	}
	if count > 20 {
		return nil, domain.InvalidInput("count", "count max 20")
	}
	bars, err := s.Snapshot.SnapshotBars(snap, seriesID, r)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	totalAll, err := s.Snapshot.SnapshotBars(snap, seriesID, domain.Range{Start: barsStart(), End: barsEnd()})
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	binding := cursorBinding(actor.ID, snap, seriesID, fmt.Sprint(fieldIDs), fmt.Sprint(r))
	offset := 0
	if cur := paramString(params, "cursor"); cur != "" {
		c, err := decodeCursor(cur)
		if err != nil || c.Hash != binding {
			return nil, domain.Forbidden("cursor not bound to this actor/snapshot/filter")
		}
		offset = c.Offset
	}
	res := sampleResult{Rows: []sampleRow{}, TotalEligible: len(bars)}
	limit := int(count)
	// Whole-stock guard (04): a sample covering the entire stock is
	// reduced to total-1; a single-row stock yields metadata only.
	// WHY >=: count above the stock size would disclose everything too.
	if len(bars) == len(totalAll) && int(count) >= len(bars) {
		if len(bars) <= 1 {
			res.Reason = "single-row stock: metadata only"
			return res, nil
		}
		limit = len(bars) - 1
		res.Reason = "sample reduced: whole stock is never disclosed"
	}
	sort.Slice(bars, func(i, j int) bool { return bars[i].OpenTime.Before(bars[j].OpenTime) })
	endIdx := offset + limit
	if endIdx > len(bars) {
		endIdx = len(bars)
	}
	for _, b := range bars[offset:endIdx] {
		row := sampleRow{
			RowID:       fmt.Sprintf("%s@%s", seriesID, domain.FormatUTC(b.OpenTime)),
			Values:      map[string]any{},
			MissingMask: map[string]bool{},
			NullMask:    map[string]bool{},
			RevisionID:  fmt.Sprintf("rev_%d", b.OpenTime.UnixMilli()),
		}
		for _, f := range fieldIDs {
			switch b.Presence[f] {
			case domain.Missing:
				row.MissingMask[f] = true
				row.Values[f] = nil
			case domain.Null:
				row.NullMask[f] = true
				row.Values[f] = nil
			default:
				row.Values[f] = barValue(b, f)
			}
		}
		res.Rows = append(res.Rows, row)
	}
	if endIdx < len(bars) {
		res.NextCursor = encodeCursor(endIdx, binding)
	}
	return res, nil
}

func barValue(b domain.Bar, field string) string {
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
	case "openTime":
		return domain.FormatUTC(b.OpenTime)
	}
	return ""
}

func barsStart() time.Time { return time.Date(1678, 1, 1, 0, 0, 0, 0, time.UTC) }
func barsEnd() time.Time   { return time.Date(2261, 12, 31, 23, 59, 59, 0, time.UTC) }
