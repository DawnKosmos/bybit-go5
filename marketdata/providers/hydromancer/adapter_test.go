package hydromancer

import (
	"strings"
	"testing"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// WHY Deterministische Absicherung des Blockers: verhindert, dass ein
// späterer Umbau unbemerkt einen aktiven Client oder einen PASS-Status
// für einen nicht verifizierten Vertrag einschmuggelt (Plan §4.5/P5).
func TestHydromancerBlockedWithoutActiveClient(t *testing.T) {
	a := NewAdapter()
	r := app.NewProviderRegistry()
	if err := r.Register(a); err != nil {
		t.Fatal(err)
	}
	for _, envPresent := range []bool{false, true} {
		r.EnvPresent = func(string) bool { return envPresent }
		rows := r.Inventory("hydromancer", "", "")
		if len(rows) != 3 {
			t.Fatalf("rows=%d, want 3", len(rows))
		}
		for _, row := range rows {
			if row.Status != "blocked" || row.AccessStatus != "blocked" ||
				row.PipelineEnabled || row.LiveStatus != "NOT_RUN" {
				t.Fatalf("unexpected blocked descriptor %+v", row)
			}
			if !strings.Contains(row.DisabledReason, "Endpunkt-/Parquet-Pfad") {
				t.Fatalf("missing concrete contract reason: %+v", row)
			}
		}
		status, reason := r.AccessStatusOf(Capabilities()[0])
		if status != "blocked" || reason == "" {
			t.Fatalf("access=%s reason=%q", status, reason)
		}
	}
	if _, err := a.Instruments(BarsCapabilityID); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("Instruments must fail closed, got %v", err)
	}
	if len(a.FieldCatalog(BarsCapabilityID)) != 0 {
		t.Fatal("no invented field catalog allowed")
	}
}
