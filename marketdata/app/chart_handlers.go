package app

import (
	"fmt"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/compute"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

type chartPoint struct {
	Time     string  `json:"time"`
	Open     *string `json:"open"`
	High     *string `json:"high"`
	Low      *string `json:"low"`
	Close    *string `json:"close"`
	Volume   *string `json:"volume"`
	Turnover *string `json:"turnover"`
}

type chartSeries struct {
	SeriesID        string       `json:"seriesId"`
	Unit            string       `json:"unit"`
	Raster          string       `json:"raster"`
	Points          []chartPoint `json:"points"`
	GapMask         []string     `json:"gapMask"`
	PartialMask     []string     `json:"partialMask"`
	ProvisionalMask []string     `json:"provisionalMask"`
	RevisionIDs     []string     `json:"revisionIds"`
}

type chartResult struct {
	Series []chartSeries `json:"series"`
	Raster string        `json:"raster"`
}

const maxChartPointsHard = 2000 // 04 HTTP ceiling; pointBudget narrows it

func (s *Service) loadSeriesBars(snap, sid string, r domain.Range) ([]domain.Bar, *domain.AppError) {
	seriesList, err := s.Snapshot.SnapshotSeries(snap)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: err.Error()}
	}
	found := false
	for _, x := range seriesList {
		if x == sid {
			found = true
		}
	}
	if !found {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "series not in snapshot: " + sid}
	}
	bars, err := s.Snapshot.SnapshotBars(snap, sid, r)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	return bars, nil
}

func bucketToPoint(bk compute.Bucket) chartPoint {
	p := chartPoint{Time: domain.FormatUTC(bk.Start)}
	set := func(dst **string, v string, pres domain.Presence) {
		if pres == domain.Present {
			s := v
			*dst = &s
		}
	}
	set(&p.Open, bk.Bar.Open, bk.Bar.Presence["open"])
	set(&p.High, bk.Bar.High, bk.Bar.Presence["high"])
	set(&p.Low, bk.Bar.Low, bk.Bar.Presence["low"])
	set(&p.Close, bk.Bar.Close, bk.Bar.Presence["close"])
	set(&p.Volume, bk.Bar.Volume, bk.Bar.Presence["volume"])
	set(&p.Turnover, bk.Bar.Turnover, bk.Bar.Presence["turnover"])
	return p
}

func buildChartSeries(sid string, bars []domain.Bar, raster time.Duration) (chartSeries, []compute.Bucket, *domain.AppError) {
	buckets, err := compute.AggregateBars(bars, raster)
	if err != nil {
		return chartSeries{}, nil, domain.InvalidInput("raster", err.Error())
	}
	cs := chartSeries{
		SeriesID: sid, Unit: "ohlcv", Raster: compute.FormatRaster(raster),
		Points: []chartPoint{}, GapMask: []string{}, PartialMask: []string{},
		ProvisionalMask: []string{}, RevisionIDs: []string{},
	}
	seenRef := map[string]bool{}
	for _, bk := range buckets {
		cs.Points = append(cs.Points, bucketToPoint(bk))
		if bk.Partial {
			cs.PartialMask = append(cs.PartialMask, domain.FormatUTC(bk.Start))
		}
		if !bk.Final {
			cs.ProvisionalMask = append(cs.ProvisionalMask, domain.FormatUTC(bk.Start))
		}
		if bk.Bar.RawRef != "" && !seenRef[bk.Bar.RawRef] {
			seenRef[bk.Bar.RawRef] = true
			cs.RevisionIDs = append(cs.RevisionIDs, bk.Bar.RawRef)
		}
	}
	for _, g := range compute.GapStarts(buckets, raster) {
		cs.GapMask = append(cs.GapMask, domain.FormatUTC(g))
	}
	return cs, buckets, nil
}

// handleChart implements chart_get (03): raster is part of the factual
// selection — over-budget answers LIMIT with a suggested coarser
// raster, never a silent switch (04).
func (s *Service) handleChart(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := s.snapshotReady("chart_get"); err != nil {
		return nil, err
	}
	snap := paramString(params, "snapshotId")
	if !s.Snapshot.SnapshotExists(snap) {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "snapshot not found: " + snap}
	}
	if exec := paramString(params, "execution"); exec == "job" {
		return nil, domain.Unavailable("chart_get job execution (interactive v1, A6)")
	}
	if ax := paramString(params, "timeAxis"); ax != "" && ax != "event" {
		// WHY unavailable: bar snapshots store no publication/receipt
		// times; a chart on those axes would fabricate buckets.
		return nil, domain.Unavailable("chart_get timeAxis " + ax + " (not stored for bars)")
	}
	r, aerr := paramRange(params)
	if aerr != nil {
		return nil, aerr
	}
	rasterStr := paramString(params, "raster")
	raster, err := compute.ParseRaster(rasterStr)
	if err != nil {
		return nil, domain.InvalidInput("raster", err.Error())
	}
	budget := paramInt(params, "pointBudget")
	if budget == 0 {
		budget = 200
	}
	if budget < 0 {
		return nil, domain.InvalidInput("pointBudget", "must be >= 0")
	}
	if budget > maxChartPointsHard {
		budget = maxChartPointsHard
	}
	seriesIDs := paramStringList(params, "seriesIds")
	if len(seriesIDs) == 0 || len(seriesIDs) > 20 {
		return nil, domain.InvalidInput("seriesIds", "1-20 seriesIds required")
	}
	res := chartResult{Series: []chartSeries{}, Raster: compute.FormatRaster(raster)}
	total := 0
	for _, sid := range seriesIDs {
		bars, aerr := s.loadSeriesBars(snap, sid, r)
		if aerr != nil {
			return nil, aerr
		}
		cs, _, aerr := buildChartSeries(sid, bars, raster)
		if aerr != nil {
			return nil, aerr
		}
		total += len(cs.Points)
		res.Series = append(res.Series, cs)
	}
	if total > int(budget) {
		suggested := compute.CoarserRaster(raster, r.Start, r.End, int(budget)/maxInt(1, len(seriesIDs)))
		return nil, &domain.AppError{
			Code:    domain.ErrLimit,
			Message: fmt.Sprintf("chart exceeds pointBudget %d (%d points); suggested raster %s", budget, total, compute.FormatRaster(suggested)),
		}
	}
	return res, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

type indicatorPoint struct {
	Time   string  `json:"time"`
	Value  *string `json:"value"`
	Reason *string `json:"reason,omitempty"`
}

type indicatorSeries struct {
	SeriesID    string           `json:"seriesId"`
	IndicatorID string           `json:"indicatorId"`
	Version     int64            `json:"version"`
	Unit        string           `json:"unit"`
	Points      []indicatorPoint `json:"points"`
}

type indicatorResult struct {
	Series     []chartSeries     `json:"series"`
	Raster     string            `json:"raster"`
	Indicators []indicatorSeries `json:"indicators"`
}

// handleIndicator implements indicator_get (04): SMA over final closes,
// N-1 previous bars of the same snapshot loaded for warm-up, output
// time = end of the last candle used.
func (s *Service) handleIndicator(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := s.snapshotReady("indicator_get"); err != nil {
		return nil, err
	}
	snap := paramString(params, "snapshotId")
	if !s.Snapshot.SnapshotExists(snap) {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "snapshot not found: " + snap}
	}
	if paramString(params, "indicatorId") != compute.SMAID {
		return nil, domain.InvalidInput("indicatorId", "unsupported indicator (v1: sma)")
	}
	if paramInt(params, "indicatorVersion") != compute.SMAVersion {
		return nil, domain.InvalidInput("indicatorVersion", "unsupported version (v1: 1)")
	}
	period := int64(20)
	if p, ok := params["parameters"].(map[string]any); ok {
		if v, ok2 := p["period"]; ok2 {
			f, ok3 := v.(float64)
			if !ok3 {
				return nil, domain.InvalidInput("parameters.period", "must be an integer")
			}
			period = int64(f)
		}
	}
	if period < compute.SMAMin || period > compute.SMAMax {
		return nil, domain.InvalidInput("parameters.period", fmt.Sprintf("range [%d,%d]", compute.SMAMin, compute.SMAMax))
	}
	if ax := paramString(params, "timeAxis"); ax != "" && ax != "event" {
		return nil, domain.Unavailable("indicator_get timeAxis " + ax + " (not stored for bars)")
	}
	r, aerr := paramRange(params)
	if aerr != nil {
		return nil, aerr
	}
	raster, err := compute.ParseRaster(paramString(params, "raster"))
	if err != nil {
		return nil, domain.InvalidInput("raster", err.Error())
	}
	seriesIDs := paramStringList(params, "seriesIds")
	if len(seriesIDs) == 0 || len(seriesIDs) > 20 {
		return nil, domain.InvalidInput("seriesIds", "1-20 seriesIds required")
	}
	// Warm-up lookback: period buckets before the window, same snapshot.
	lookback := time.Duration(period) * raster
	wide := domain.Range{Start: r.Start.Add(-lookback), End: r.End}
	res := indicatorResult{Series: []chartSeries{}, Raster: compute.FormatRaster(raster), Indicators: []indicatorSeries{}}
	for _, sid := range seriesIDs {
		bars, aerr := s.loadSeriesBars(snap, sid, wide)
		if aerr != nil {
			return nil, aerr
		}
		cs, buckets, aerr := buildChartSeries(sid, bars, raster)
		if aerr != nil {
			return nil, aerr
		}
		// Chart series restricted to the requested window.
		cs.Points = filterPoints(cs.Points, r)
		cs.PartialMask = filterTimes(cs.PartialMask, r)
		cs.ProvisionalMask = filterTimes(cs.ProvisionalMask, r)
		cs.GapMask = filterTimes(cs.GapMask, r)
		res.Series = append(res.Series, cs)
		pts, err := compute.ComputeSMA(buckets, int(period))
		if err != nil {
			return nil, domain.InvalidInput("parameters.period", err.Error())
		}
		is := indicatorSeries{SeriesID: sid, IndicatorID: compute.SMAID, Version: compute.SMAVersion, Unit: "price", Points: []indicatorPoint{}}
		for _, p := range pts {
			// Output only buckets starting inside the window.
			bstart := p.Time.Add(-raster)
			if bstart.Before(r.Start) || !bstart.Before(r.End) {
				continue
			}
			is.Points = append(is.Points, indicatorPoint{Time: domain.FormatUTC(p.Time), Value: p.Value, Reason: p.Reason})
		}
		res.Indicators = append(res.Indicators, is)
	}
	return res, nil
}
