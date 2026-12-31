package storage

import (
	"bytes"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func mustBar(t *testing.T, openMs int64, close string, turnover string, turnoverPresence domain.Presence) domain.Bar {
	t.Helper()
	open := time.UnixMilli(openMs).UTC()
	end, _ := domain.AddInterval(open, domain.IntervalPT1M)
	b := domain.Bar{
		SeriesID: "series_1", OpenTime: open, EndExclusive: end,
		Open: "100.0", High: "101.0", Low: "99.0", Close: close,
		Volume: "1.5", Turnover: turnover,
		Presence: map[string]domain.Presence{
			"open": domain.Present, "high": domain.Present, "low": domain.Present,
			"close": domain.Present, "volume": domain.Present, "turnover": turnoverPresence,
		},
		Final: true, InstrumentVersion: 3, RawRef: "rawhash", RowPos: 7,
	}
	return b
}

func TestParquetBarsRoundtrip(t *testing.T) {
	bars := []domain.Bar{
		mustBar(t, 1767225600000, "100.5", "150.25", domain.Present),
		mustBar(t, 1767225660000, "99.75", "", domain.Missing), // oracle Feldbefund
		mustBar(t, 1767225720000, "100.000000000000000001", "0", domain.Present),
	}
	var buf bytes.Buffer
	if err := WriteBarsParquet(&buf, bars); err != nil {
		t.Fatal(err)
	}
	if buf.Len() < 4 || string(buf.Bytes()[buf.Len()-4:]) != "PAR1" {
		t.Fatalf("not a parquet file (%d bytes)", buf.Len())
	}
	got, err := ReadBarsParquet(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("rows=%d", len(got))
	}
	for i := range bars {
		if got[i].Close != mustCanon(t, bars[i].Close) {
			t.Errorf("row %d close=%s want %s", i, got[i].Close, mustCanon(t, bars[i].Close))
		}
		if got[i].OpenTime != bars[i].OpenTime || got[i].RowPos != 7 || got[i].InstrumentVersion != 3 {
			t.Errorf("row %d meta mismatch: %+v", i, got[i])
		}
	}
	if got[1].Presence["turnover"] != domain.Missing || got[1].Turnover != "" {
		t.Errorf("missing turnover must stay missing, got %q presence=%v", got[1].Turnover, got[1].Presence["turnover"])
	}
	if got[0].Turnover != "150.25" {
		t.Errorf("turnover=%s", got[0].Turnover)
	}
}

// WHY parquet-go infers its schema on the first Write; without an explicit
// schema, Close() panics on zero rows. An empty provider page must still
// produce a valid, readable Parquet artifact so the catalog is created or
// updated instead of tearing down the HTTP connection.
func TestWriteBarsParquetEmptyCreatesValidArtifact(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteBarsParquet(&buf, nil); err != nil {
		t.Fatalf("empty bars parquet: %v", err)
	}
	if buf.Len() < 4 || string(buf.Bytes()[buf.Len()-4:]) != "PAR1" {
		t.Fatalf("empty bars artifact is not parquet (%d bytes)", buf.Len())
	}
	got, err := ReadBarsParquetBytes(buf.Bytes())
	if err != nil {
		t.Fatalf("read empty bars parquet: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("empty artifact decoded %d rows", len(got))
	}
}

func mustCanon(t *testing.T, s string) string {
	t.Helper()
	c, err := domain.CanonicalDecimal(s)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestDecimal128OverflowLockedNotRounded(t *testing.T) {
	// 20 fractional digits > scale 18: error, never a rounded write (02).
	if _, err := EncodeDecimal128("1.12345678901234567890"); err == nil {
		t.Fatal("scale overflow must fail")
	}
	// 39 significant digits > precision 38.
	if _, err := EncodeDecimal128("123456789012345678901234567890123456789"); err == nil {
		t.Fatal("precision overflow must fail")
	}
	// Negative roundtrip exact.
	enc, err := EncodeDecimal128("-2.5")
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeDecimal128(enc)
	if err != nil || back != "-2.5" {
		t.Fatalf("back=%s err=%v", back, err)
	}
}
