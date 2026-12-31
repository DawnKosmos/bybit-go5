package app

import (
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/compute"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

type compareRow struct {
	MetricID      string  `json:"metricId"`
	MetricVersion int64   `json:"metricVersion"`
	Unit          string  `json:"unit"`
	ValueA        any     `json:"valueA"`
	ValueB        any     `json:"valueB"`
	Diff          *string `json:"diff"`
	Reason        *string `json:"reason,omitempty"`
}

type compareResult struct {
	SeriesA      string       `json:"seriesA"`
	SeriesB      string       `json:"seriesB"`
	Raster       string       `json:"raster"`
	MatchedCount int          `json:"matchedCount"`
	UnmatchedA   int          `json:"unmatchedA"`
	UnmatchedB   int          `json:"unmatchedB"`
	Rows         []compareRow `json:"rows"`
}

const metricReturnsCorrelation = "returns-correlation"

// handleCompare implements compare_get (03/04): exactly two series,
// shared metric intersection, A-B diffs, Pearson on paired returns.
// No silent filling: unmatched buckets are counted, never invented.
func (s *Service) handleCompare(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := s.snapshotReady("compare_get"); err != nil {
		return nil, err
	}
	snap := paramString(params, "snapshotId")
	if !s.Snapshot.SnapshotExists(snap) {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "snapshot not found: " + snap}
	}
	if ax := paramString(params, "timeAxis"); ax != "" && ax != "event" {
		return nil, domain.Unavailable("compare_get timeAxis " + ax + " (not stored for bars)")
	}
	r, aerr := paramRange(params)
	if aerr != nil {
		return nil, aerr
	}
	seriesIDs := paramStringList(params, "seriesIds")
	if len(seriesIDs) != 2 {
		return nil, domain.InvalidInput("seriesIds", "exactly two seriesIds required")
	}
	metricIDs := paramStringList(params, "metricIds")
	if len(metricIDs) == 0 {
		return nil, domain.InvalidInput("metricIds", "metricIds required")
	}
	barsA, aerr := s.loadSeriesBars(snap, seriesIDs[0], r)
	if aerr != nil {
		return nil, aerr
	}
	barsB, aerr := s.loadSeriesBars(snap, seriesIDs[1], r)
	if aerr != nil {
		return nil, aerr
	}
	// Compatibility: identical source intervals, or an explicit
	// comparisonRaster both sides can aggregate to (03).
	ivA, ivB := seriesInterval(barsA), seriesInterval(barsB)
	rasterStr := paramString(params, "comparisonRaster")
	var raster time.Duration
	if rasterStr != "" {
		var err error
		raster, err = compute.ParseRaster(rasterStr)
		if err != nil {
			return nil, domain.InvalidInput("comparisonRaster", err.Error())
		}
	} else if ivA > 0 && ivA == ivB {
		raster = ivA
	} else {
		return nil, domain.Unavailable("compare_get: series intervals differ; comparisonRaster required")
	}
	bucketsA, err1 := compute.AggregateBars(barsA, raster)
	bucketsB, err2 := compute.AggregateBars(barsB, raster)
	if err1 != nil || err2 != nil {
		e := err1
		if e == nil {
			e = err2
		}
		return nil, domain.InvalidInput("comparisonRaster", e.Error())
	}
	timesA := map[time.Time]bool{}
	for _, b := range bucketsA {
		timesA[b.Start] = true
	}
	matched, unmatchedB := 0, 0
	timesB := map[time.Time]bool{}
	for _, b := range bucketsB {
		timesB[b.Start] = true
		if timesA[b.Start] {
			matched++
		} else {
			unmatchedB++
		}
	}
	unmatchedA := 0
	for _, b := range bucketsA {
		if !timesB[b.Start] {
			unmatchedA++
		}
	}
	aggA, aggB := bucketBars(bucketsA), bucketBars(bucketsB)
	listingA, knownA := s.Snapshot.ListingStart(seriesIDs[0])
	listingB, knownB := s.Snapshot.ListingStart(seriesIDs[1])
	fields := paramStringList(params, "fieldIds")
	res := compareResult{
		SeriesA: seriesIDs[0], SeriesB: seriesIDs[1], Raster: compute.FormatRaster(raster),
		MatchedCount: matched, UnmatchedA: unmatchedA, UnmatchedB: unmatchedB,
		Rows: []compareRow{},
	}
	for _, mid := range metricIDs {
		if mid == metricReturnsCorrelation {
			v, n, reason := compute.PearsonReturns(
				compute.LogReturnAt(aggA), compute.LogReturnAt(aggB))
			row := compareRow{MetricID: mid, MetricVersion: 1, Unit: "ratio", ValueA: int64(n)}
			if v != nil {
				row.ValueB = *v
			}
			if reason != "" {
				rs := reason
				row.Reason = &rs
			}
			res.Rows = append(res.Rows, row)
			continue
		}
		def, ok := compute.Metrics[mid]
		if !ok {
			return nil, domain.InvalidInput("metricIds", "unknown metric id: "+mid)
		}
		rowsA, err := compute.ComputeQuality(aggA, r, listingA, knownA, []string{mid}, fields, nil)
		if err != nil {
			return nil, domain.InvalidInput("metricIds", err.Error())
		}
		rowsB, err := compute.ComputeQuality(aggB, r, listingB, knownB, []string{mid}, fields, nil)
		if err != nil {
			return nil, domain.InvalidInput("metricIds", err.Error())
		}
		row := compareRow{MetricID: mid, MetricVersion: def.Version, Unit: def.Unit}
		if len(rowsA) > 0 {
			row.ValueA = rowsA[0].Value
		}
		if len(rowsB) > 0 {
			row.ValueB = rowsB[0].Value
		}
		if sa, ok1 := row.ValueA.(string); ok1 {
			if sb, ok2 := row.ValueB.(string); ok2 {
				if d, derr := compute.SubDecimal(sa, sb); derr == nil {
					row.Diff = &d
				}
			}
		}
		res.Rows = append(res.Rows, row)
	}
	return res, nil
}

func seriesInterval(bars []domain.Bar) time.Duration {
	if len(bars) == 0 {
		return 0
	}
	return bars[0].EndExclusive.Sub(bars[0].OpenTime)
}

func bucketBars(buckets []compute.Bucket) []domain.Bar {
	out := make([]domain.Bar, 0, len(buckets))
	for _, b := range buckets {
		out = append(out, b.Bar)
	}
	return out
}
