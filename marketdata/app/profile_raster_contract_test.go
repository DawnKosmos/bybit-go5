package app_test

import (
	"testing"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// TestProfileGetRejectsRaster pins Befund B4 from the browser run:
// profile_get/compare_get (analysisBase) have no raster field — only
// chart_get/indicator_get do. The dashboard sent selectionParts()
// (incl. raster) to profile_get and every analysis failed with
// INVALID_INPUT. This test proves both halves: without raster the op
// answers; with raster the strict registry validation still refuses.
func TestProfileGetRejectsRaster(t *testing.T) {
	r := a6Rig(t, barsRange("series_1", 0, 5, nil))
	base := map[string]any{
		"snapshotId": "snap_a6", "seriesIds": []any{"series_1"}, "range": rangeParams(0, 5),
		"timeAxis": "event", "metricIds": []any{"slot-coverage"}, "groupBy": "series",
	}
	if _, aerr := r.dispatch("profile_get", base); aerr != nil {
		t.Fatalf("profile_get without raster must answer: %+v", aerr)
	}
	withRaster := map[string]any{}
	for k, v := range base {
		withRaster[k] = v
	}
	withRaster["raster"] = "PT1M"
	_, aerr := r.dispatch("profile_get", withRaster)
	if aerr == nil || aerr.Code != domain.ErrInvalidInput {
		t.Fatalf("profile_get with raster must stay INVALID_INPUT (strict registry): %+v", aerr)
	}
}
