package dukascopy

import (
	"strings"
	"testing"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// WHY Deterministische Kosten-/Vertragsabsicherung: verhindert, dass
// ein späterer Umbau ohne verifizierten Vertrag und ohne Kostenfreigabe
// einen S3-Client oder PASS-Status einschmuggelt (Plan §4.5/P6).
func TestDukascopyBlockedWithoutCostTriggeringClient(t *testing.T) {
	a := NewAdapter()
	r := app.NewProviderRegistry()
	if err := r.Register(a); err != nil {
		t.Fatal(err)
	}
	rows := r.Inventory("dukascopy", "", "")
	if len(rows) != 1 {
		t.Fatalf("rows=%d, want 1", len(rows))
	}
	row := rows[0]
	if row.Status != "blocked" || row.AccessStatus != "blocked" ||
		row.PipelineEnabled || row.LiveStatus != "NOT_RUN" {
		t.Fatalf("unexpected blocked descriptor %+v", row)
	}
	if !strings.Contains(row.DisabledReason, "Kostenbudget") {
		t.Fatalf("missing concrete cost/contract reason: %+v", row)
	}
	status, reason := r.AccessStatusOf(Capabilities()[0])
	if status != "blocked" || reason == "" {
		t.Fatalf("access=%s reason=%q", status, reason)
	}
	if _, err := a.Instruments(TicksCapabilityID); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("Instruments must fail closed, got %v", err)
	}
	if len(a.FieldCatalog(TicksCapabilityID)) != 0 {
		t.Fatal("no invented field catalog allowed")
	}
}
