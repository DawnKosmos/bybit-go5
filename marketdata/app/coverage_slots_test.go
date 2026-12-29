package app_test

import (
	"testing"
	"time"
)

func TestCoverageSlotsGapsAndUnknownListing(t *testing.T) {
	r := newRig(t)
	if _, err := r.store.PublishBarsPage("j1", "series_1", "snap_c", "cur",
		barsRange("series_1", 0, 3, nil), []byte(`{"retCode":0,"p":1}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.store.PublishBarsPage("j2", "series_1", "snap_d", "cur",
		barsRange("series_1", 4, 1, nil), []byte(`{"retCode":0,"p":2}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.store.PublishBarsPage("j3", "series_unknown", "snap_u", "cur",
		barsRange("series_unknown", 0, 2, nil), []byte(`{"retCode":0,"p":3}`)); err != nil {
		t.Fatal(err)
	}
	type covItem struct {
		ExpectedSlots int    `json:"expectedSlots"`
		ObservedSlots int    `json:"observedSlots"`
		Duplicates    int    `json:"duplicates"`
		DenominatorOk bool   `json:"denominatorOk"`
		ListingState  string `json:"listingState"`
		Coverage      string `json:"coverage"`
		Reason        string `json:"reason"`
		Gaps          []struct {
			Start time.Time `json:"start"`
			End   time.Time `json:"end"`
		} `json:"gaps"`
	}
	env, aerr := r.dispatch("coverage_get", map[string]any{
		"seriesIds": []any{"series_1"}, "range": rangeParams(0, 5), "discoveryVersion": "d1",
	})
	if aerr != nil {
		t.Fatalf("coverage_get: %+v", aerr)
	}
	var cov struct {
		Items []covItem `json:"items"`
	}
	decodeInto(t, env.Result, &cov)
	if len(cov.Items) != 1 {
		t.Fatalf("items=%+v", cov.Items)
	}
	it := cov.Items[0]
	if !it.DenominatorOk || it.ExpectedSlots != 5 || it.ObservedSlots != 4 || it.Duplicates != 0 || it.ListingState != "confirmed" {
		t.Fatalf("counts=%+v", it)
	}
	if it.Coverage != "0.8" || len(it.Gaps) != 1 ||
		!it.Gaps[0].Start.Equal(t0.Add(3*time.Minute)) || !it.Gaps[0].End.Equal(t0.Add(4*time.Minute)) {
		t.Fatalf("coverage=%+v", it)
	}

	envU, aerr := r.dispatch("coverage_get", map[string]any{
		"seriesIds": []any{"series_unknown"}, "range": rangeParams(0, 2), "discoveryVersion": "d1",
	})
	if aerr != nil {
		t.Fatalf("coverage unknown listing: %+v", aerr)
	}
	var covU struct {
		Items []covItem `json:"items"`
	}
	decodeInto(t, envU.Result, &covU)
	u := covU.Items[0]
	// WHY aktualisierte Erwartung (Fixplan §3): fehlende Registrierung
	// wird getrennt zurückgegeben (listingState + eigener Grund) und
	// der bestätigte Umfang (2 Minuten) kommt auch ohne Nenner mit —
	// die alte Pauschalantwort "unknown listing epoch" ist abgelöst.
	if u.DenominatorOk || u.ListingState != "not_registered" ||
		u.Reason != "Serie nicht registriert. Gespeicherte Minuten sind bestätigt, die übrige Verfügbarkeit ist offen." ||
		u.ObservedSlots != 2 || len(u.Gaps) != 0 || u.Coverage != "" {
		t.Fatalf("unknown listing must stay neutral: %+v", u)
	}
}
