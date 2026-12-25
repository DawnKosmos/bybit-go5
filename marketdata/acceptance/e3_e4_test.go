package acceptance_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// E3/E4 acceptance: isolation/idempotency and identical channel limits.

// E3 Isolation: repeated same-key start creates one job; identical full
// follow-up order consumes zero provider requests.
func TestE3IsolationAndNullRequests(t *testing.T) {
	r := newAcceptance(t)
	seed(t, r, "series_1", "snap_e3", minutes(10))
	budget := map[string]any{"maxRequests": 100.0, "maxBytes": 536870912.0}
	req := map[string]any{
		"seriesIds": []any{"series_1"}, "range": rng(0, 10), "discoveryVersion": "d1",
		"mode": "history", "budget": budget,
	}
	_, body := r.http("fetch_plan", req)
	var plan struct{ PlanID, PlanHash string }
	decodeResult(t, body, &plan)
	start := map[string]any{"planId": plan.PlanID, "planHash": plan.PlanHash, "idempotencyKey": "e3_key"}
	first := r.mcp("fetch_start", start)
	second := r.mcp("fetch_start", start)
	if first.Error != nil || second.Error != nil {
		t.Fatalf("starts: %+v %+v", first.Error, second.Error)
	}
	j1 := first.Envelope.Result.(app.Job)
	j2 := second.Envelope.Result.(app.Job)
	if j1.ID != j2.ID || r.fetcher.calls != 0 {
		t.Fatalf("idempotency broken: %s vs %s calls=%d", j1.ID, j2.ID, r.fetcher.calls)
	}
	// Follow-up full order: same plan -> zero requests.
	third := r.mcp("fetch_start", map[string]any{
		"planId": plan.PlanID, "planHash": plan.PlanHash, "idempotencyKey": "e3_followup",
	})
	if third.Error != nil || r.fetcher.calls != 0 {
		t.Fatalf("follow-up: %+v calls=%d", third.Error, r.fetcher.calls)
	}
}

// E4 Grenzen: invalid combination, expired plan, foreign cursor,
// missing right, oversized scan LIMIT, whole small stock sample reduced.
// Both channels reject or bound identically.
func TestE4LimitsIdenticalBothChannels(t *testing.T) {
	r := newAcceptance(t)
	seed(t, r, "series_1", "snap_e4", minutes(5))
	budget := map[string]any{"maxRequests": 100.0, "maxBytes": 536870912.0}
	planReq := map[string]any{
		"seriesIds": []any{"series_1"}, "range": rng(0, 5), "discoveryVersion": "d1",
		"mode": "history", "budget": budget,
	}
	_, b := r.http("fetch_plan", planReq)
	var plan struct{ PlanID, PlanHash string }
	decodeResult(t, b, &plan)
	// Invalid combination (missing required seriesIds on coverage_get).
	st, body := r.http("coverage_get", map[string]any{"range": rng(0, 5), "discoveryVersion": "d1"})
	m := r.mcp("coverage_get", map[string]any{"range": rng(0, 5), "discoveryVersion": "d1"})
	if st != 400 || !strings.Contains(string(body), "INVALID_INPUT") || m.Error == nil || m.Error.Code != "INVALID_INPUT" {
		t.Fatalf("invalid combination: HTTP=%s MCP=%+v", body, m.Error)
	}
	// Expired plan: advance fixture clock past 15-minute TTL.
	r.svc.Clock = app.FixtureClock{T: t0.Add(3 * time.Hour)}
	expReq := map[string]any{"planId": plan.PlanID, "planHash": plan.PlanHash, "idempotencyKey": "e4_exp"}
	st, body = r.http("fetch_start", expReq)
	m = r.mcp("fetch_start", expReq)
	if st != 410 || !strings.Contains(string(body), "EXPIRED") || m.Error == nil || m.Error.Code != "EXPIRED" {
		t.Fatalf("expired plan: HTTP=%d %s MCP=%+v", st, body, m.Error)
	}
	r.svc.Clock = app.FixtureClock{T: t0.Add(2 * time.Hour)}
	// Foreign cursor.
	sampleReq := map[string]any{
		"snapshotId": "snap_e4", "seriesId": "series_1", "range": rng(0, 5),
		"fieldIds": []any{"close"}, "count": 2.0,
	}
	sres := r.mcp("sample_get", sampleReq)
	if sres.Error != nil {
		t.Fatalf("sample: %+v", sres.Error)
	}
	sb, _ := json.Marshal(sres.Envelope.Result)
	var sample struct {
		NextCursor string `json:"nextCursor"`
	}
	decode(t, sb, &sample)
	foreign := r.actor
	foreign.ID = "actor_foreign"
	fres := r.bridge.Call(foreign, "sample_get", map[string]any{
		"snapshotId": "snap_e4", "seriesId": "series_1", "range": rng(0, 5),
		"fieldIds": []any{"close"}, "count": 2.0, "cursor": sample.NextCursor,
	})
	if fres.Error == nil || fres.Error.Code != "FORBIDDEN" {
		t.Fatalf("foreign cursor: %+v", fres.Error)
	}
	// Missing right on both channels.
	none := app.Actor{ID: "actor_none", Rights: map[string]bool{}}
	r.resolved = none
	st, _ = r.http("capabilities_list", map[string]any{})
	m = r.bridge.Call(none, "capabilities_list", map[string]any{})
	r.resolved = r.actor
	if st != 403 || m.Error == nil || m.Error.Code != "FORBIDDEN" {
		t.Fatalf("missing right: HTTP=%d MCP=%+v", st, m.Error)
	}
	// Oversized scan: chart with pointBudget 1 -> LIMIT, suggestion only.
	chartReq := map[string]any{
		"snapshotId": "snap_e4", "seriesIds": []any{"series_1"}, "range": rng(0, 5),
		"timeAxis": "event", "raster": "PT1M", "pointBudget": 1.0,
	}
	st, body = r.http("chart_get", chartReq)
	m = r.mcp("chart_get", chartReq)
	if !strings.Contains(string(body), "LIMIT") || m.Error == nil || m.Error.Code != "LIMIT" ||
		!strings.Contains(m.Error.Message, "suggested raster") {
		t.Fatalf("oversized scan: HTTP=%s MCP=%+v", body, m.Error)
	}
	// Whole small stock sample reduced to total-1 on both channels.
	allReq := map[string]any{
		"snapshotId": "snap_e4", "seriesId": "series_1", "range": rng(0, 5),
		"fieldIds": []any{"close"}, "count": 20.0,
	}
	_, hs := r.http("sample_get", allReq)
	ms := r.mcp("sample_get", allReq)
	hb, _ := json.Marshal(ms.Envelope.Result)
	if !strings.Contains(string(hs), "whole stock") || !strings.Contains(string(hb), "whole stock") {
		t.Fatalf("sample guard: HTTP=%s MCP=%s", hs, hb)
	}
}
