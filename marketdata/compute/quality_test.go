package compute

// Deterministische Verträge für field-missing (Fixplan infokarte-unbekannt
// §2): stabile Feldkennung + getrennte Zähler (fehlend/explizit leer)
// auch bei 0 Zeilen; eine eingetragene Null ("0" mit Presence Present)
// zählt als vorhandener Wert, nie als fehlend.
import (
	"strings"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func mustWindow() domain.Range {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return domain.Range{Start: start, End: start.Add(time.Hour)}
}

func barAt(min int, volume string, vp domain.Presence) domain.Bar {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(min) * time.Minute)
	return domain.Bar{
		SeriesID: "instr_spot_BTCUSDT",
		OpenTime: start,
		Volume:   volume,
		Presence: map[string]domain.Presence{"volume": vp},
	}
}

func TestFieldMissingStructuredCounts(t *testing.T) {
	bars := []domain.Bar{
		barAt(0, "0", domain.Present), // eingetragene Null = vorhanden
		barAt(1, "1.5", domain.Present),
		barAt(2, "", domain.Missing),
		barAt(3, "", domain.Null),
	}
	rows, err := ComputeQuality(bars, mustWindow(), time.Time{}, false, []string{"field-missing"}, []string{"volume"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows=%d want 1", len(rows))
	}
	r := rows[0]
	if r.FieldID != "volume" || r.MissingCount != 1 || r.NullCount != 1 || r.ObservedRows != 4 {
		t.Fatalf("structured=(%q missing=%d null=%d observed=%d) want (volume 1 1 4)",
			r.FieldID, r.MissingCount, r.NullCount, r.ObservedRows)
	}
	if r.ValidCount != 2 || r.ExcludedCount != 2 {
		t.Fatalf("valid=%d excluded=%d want 2/2", r.ValidCount, r.ExcludedCount)
	}
	if r.Reason == nil || *r.Reason != "missing=1 null=1 field=volume" {
		t.Fatalf("reason=%v want missing=1 null=1 field=volume", r.Reason)
	}
}

func TestFieldMissingZeroRowsKeepsFieldID(t *testing.T) {
	rows, err := ComputeQuality(nil, mustWindow(), time.Time{}, false, []string{"field-missing"}, []string{"volume"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows=%d want 1", len(rows))
	}
	r := rows[0]
	// WHY: früher trug die 0-Zeilen-Zeile nur "no observed rows" ohne
	// Feldkennung — das Frontend konnte sie keinem Feld zuordnen.
	if r.FieldID != "volume" || r.MissingCount != 0 || r.NullCount != 0 || r.ObservedRows != 0 {
		t.Fatalf("zero-row structured=(%q %d %d %d) want (volume 0 0 0)",
			r.FieldID, r.MissingCount, r.NullCount, r.ObservedRows)
	}
	if r.Value != nil {
		t.Fatalf("value=%v want nil bei 0 Zeilen", r.Value)
	}
	if r.Reason == nil || !strings.Contains(*r.Reason, "field=volume") || !strings.Contains(*r.Reason, "no observed rows") {
		t.Fatalf("reason=%v want field=volume + no observed rows", r.Reason)
	}
}
