package domain

import (
	"testing"
	"time"
)

// TestSlotOracle02 is the synthetic oracle of 02-daten.md: minute range
// 00:00-00:05, pages deliver 04,03,03,01,00 -> 5 expected, 4 unique,
// 1 duplicate, gap [02,03), coverage 80%.
func TestSlotOracle02(t *testing.T) {
	base, _ := ParseUTC("2026-01-01T00:00:00Z")
	r := Range{Start: base, End: base.Add(5 * time.Minute)}
	obs := []time.Time{
		base.Add(4 * time.Minute), base.Add(3 * time.Minute), base.Add(3 * time.Minute),
		base.Add(1 * time.Minute), base.Add(0),
	}
	rep := CheckSlots(r, base, time.Time{}, obs)
	if rep.Expected != 5 || rep.Observed != 4 || rep.Duplicates != 1 {
		t.Fatalf("report=%+v", rep)
	}
	if len(rep.Gaps) != 1 || !rep.Gaps[0].Start.Equal(base.Add(2*time.Minute)) || !rep.Gaps[0].End.Equal(base.Add(3*time.Minute)) {
		t.Fatalf("gaps=%v want [[02,03))", rep.Gaps)
	}
	if rep.Coverage == nil || *rep.Coverage != "0.8" {
		t.Fatalf("coverage=%v want 0.8", rep.Coverage)
	}
	// Unknown listing epoch -> no fabricated quote.
	rep2 := CheckSlots(r, time.Time{}, time.Time{}, obs)
	if rep2.DenominatorOK || rep2.Coverage != nil {
		t.Fatalf("unknown denominator must null the quote: %+v", rep2)
	}
	// Filling the gap plus a correction of 03 reaches 100% in a NEW report;
	// the old report above is an immutable value (snapshot semantics, 02).
	rep3 := CheckSlots(r, base, time.Time{}, append(obs, base.Add(2*time.Minute)))
	if rep3.Coverage == nil || *rep3.Coverage != "1" {
		t.Fatalf("coverage after fill=%v", rep3.Coverage)
	}
	t.Logf("oracle: expected=5 observed=4 duplicates=1 gap=[02,03) coverage=%s", *rep.Coverage)
}
