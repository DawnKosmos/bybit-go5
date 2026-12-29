package app_test

import (
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func withRights(a app.Actor, mod func(map[string]bool)) app.Actor {
	m := map[string]bool{}
	for k, v := range a.Rights {
		m[k] = v
	}
	mod(m)
	return app.Actor{ID: a.ID, Rights: m}
}

func TestSnapshotsListOrderFilterAndRights(t *testing.T) {
	r := newRig(t)
	r.svc.Snapshot = r.store
	r.svc.Artifacts = r.store
	r.svc.ExportPlans = r.store
	publish := func(job, series, snap string, at time.Time, bars []domain.Bar) {
		t.Helper()
		atCopy := at
		r.store.Now = func() time.Time { return atCopy }
		raw := []byte(`{"retCode":0,"snap":"` + snap + `"}`)
		if _, err := r.store.PublishBarsPage(job, series, snap, "cur", bars, raw); err != nil {
			t.Fatal(err)
		}
	}
	publish("j1", "series_1", "snap_old", t0.Add(time.Hour), barsRange("series_1", 0, 3, nil))
	publish("j2", "series_1", "snap_new", t0.Add(2*time.Hour), barsRange("series_1", 3, 2, nil))
	publish("j3", "series_2", "snap_other", t0.Add(3*time.Hour), barsRange("series_2", 0, 2, nil))

	var res struct {
		Items []struct {
			SnapshotID     string `json:"snapshotId"`
			CreatedAt      string `json:"createdAt"`
			Start          string `json:"start"`
			End            string `json:"end"`
			BarObjectCount int    `json:"barObjectCount"`
			Bytes          int64  `json:"bytes"`
		} `json:"items"`
	}
	env, aerr := r.dispatch("snapshots_list", map[string]any{"seriesId": "series_1"})
	if aerr != nil {
		t.Fatalf("snapshots_list: %+v", aerr)
	}
	decodeInto(t, env.Result, &res)
	if len(res.Items) != 2 {
		t.Fatalf("items=%d want 2 (%+v)", len(res.Items), res.Items)
	}
	// Newest first (plan §5), per-series filter excludes snap_other.
	if res.Items[0].SnapshotID != "snap_new" || res.Items[1].SnapshotID != "snap_old" {
		t.Fatalf("order=%v", res.Items)
	}
	if res.Items[0].Start != domain.FormatUTC(t0.Add(3*time.Minute)) ||
		res.Items[0].End != domain.FormatUTC(t0.Add(5*time.Minute)) {
		t.Fatalf("new span=%s..%s", res.Items[0].Start, res.Items[0].End)
	}
	if res.Items[1].CreatedAt != domain.FormatUTC(t0.Add(time.Hour)) {
		t.Fatalf("old createdAt=%s", res.Items[1].CreatedAt)
	}
	if res.Items[0].BarObjectCount != 1 || res.Items[0].Bytes <= 0 {
		t.Fatalf("new meta=%+v", res.Items[0])
	}

	env2, aerr := r.dispatch("snapshots_list", map[string]any{"seriesId": "series_2"})
	if aerr != nil {
		t.Fatalf("series_2: %+v", aerr)
	}
	var res2 struct {
		Items []struct {
			SnapshotID string `json:"snapshotId"`
		} `json:"items"`
	}
	decodeInto(t, env2.Result, &res2)
	if len(res2.Items) != 1 || res2.Items[0].SnapshotID != "snap_other" {
		t.Fatalf("series_2 items=%+v", res2.Items)
	}

	env3, aerr := r.dispatch("snapshots_list", map[string]any{"seriesId": "series_none"})
	if aerr != nil {
		t.Fatalf("empty series: %+v", aerr)
	}
	var res3 struct {
		Items []any `json:"items"`
	}
	decodeInto(t, env3.Result, &res3)
	if res3.Items == nil || len(res3.Items) != 0 {
		t.Fatalf("empty series must return [], got %#v", res3.Items)
	}

	if _, aerr := r.dispatch("snapshots_list", map[string]any{"seriesId": "series_1", "bogus": 1}); aerr == nil ||
		aerr.Code != domain.ErrInvalidInput {
		t.Fatalf("unknown field: %+v", aerr)
	}
	noRead := withRights(r.actor, func(m map[string]bool) { delete(m, "read") })
	if _, aerr := r.svc.Dispatch(app.Request{OperationID: "snapshots_list", Actor: noRead,
		Params: map[string]any{"seriesId": "series_1"}}); aerr == nil || aerr.Code != domain.ErrForbidden {
		t.Fatalf("missing read right: %+v", aerr)
	}
}
