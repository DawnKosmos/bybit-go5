package domain

import (
	"testing"
	"time"
)

func TestDecimalCanonicalRoundtrip(t *testing.T) {
	cases := map[string]string{
		"001.500":    "1.5",
		"100":        "100",
		"-0.00":      "0",
		"0.10":       "0.1",
		"1e3":        "1000",
		"15e-1":      "1.5",
		"123.4500e2": "12345",
		"0.0001":     "0.0001",
		"-2.5":       "-2.5",
	}
	for in, want := range cases {
		got, err := CanonicalDecimal(in)
		if err != nil {
			t.Fatalf("CanonicalDecimal(%q): %v", in, err)
		}
		if got != want {
			t.Errorf("CanonicalDecimal(%q) = %q, want %q", in, got, want)
		}
		// Roundtrip: canonical form is a fixed point.
		again, err := CanonicalDecimal(got)
		if err != nil || again != got {
			t.Errorf("roundtrip(%q) = %q, %v", got, again, err)
		}
	}
	for _, bad := range []string{"", "1.2.3", "abc", "1/3", ".5", "1e", "--1"} {
		if _, err := CanonicalDecimal(bad); err == nil {
			t.Errorf("CanonicalDecimal(%q) must fail", bad)
		}
	}
}

func TestDecimalCompareExact(t *testing.T) {
	if !DecimalGE("0.1", "0.09") {
		t.Error("0.1 >= 0.09 must hold exactly")
	}
	if !DecimalLE("-1", "0") {
		t.Error("-1 <= 0 must hold")
	}
	if DecimalGE("99999999999999999999", "100000000000000000000") {
		t.Error("big integers must compare exactly (no float)")
	}
}

func TestUTCRoundtripAndRejections(t *testing.T) {
	in := "2026-01-01T00:05:00Z"
	tm, err := ParseUTC(in)
	if err != nil {
		t.Fatal(err)
	}
	if FormatUTC(tm) != in {
		t.Errorf("UTC roundtrip: %q != %q", FormatUTC(tm), in)
	}
	for _, bad := range []string{
		"2026-01-01T00:05:00+00:00", // offset rejected: Z only
		"2026-01-01 00:05:00",       // space separator
		"2026-01-01",                // date only
		"",
	} {
		if _, err := ParseUTC(bad); err == nil {
			t.Errorf("ParseUTC(%q) must fail", bad)
		}
	}
}

func TestRangeAndIntervalRules(t *testing.T) {
	a, _ := ParseUTC("2026-01-01T00:00:00Z")
	b, _ := ParseUTC("2026-01-01T00:05:00Z")
	if err := (Range{Start: a, End: b}).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (Range{Start: b, End: a}).Validate(); err == nil {
		t.Error("start >= end must fail")
	}
	for _, ok := range []string{"PT1M", "PT1H", "P1D", "P1W", "P1M", "PT15M"} {
		if _, err := ParseInterval(ok); err != nil {
			t.Errorf("ParseInterval(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{"1m", "PT0M", "P", "1H", ""} {
		if _, err := ParseInterval(bad); err == nil {
			t.Errorf("ParseInterval(%q) must fail", bad)
		}
	}
	// Calendar month arithmetic (UTC): Jan 31 + P1M -> Mar 3 in Go AddDate;
	// segments use month-first boundaries, so Feb is its own segment.
	jan1, _ := ParseUTC("2026-01-01T00:00:00Z")
	feb1, err := AddInterval(jan1, IntervalP1M)
	if err != nil || feb1.Month() != time.February || feb1.Day() != 1 {
		t.Errorf("P1M from Jan 1 = %v, %v", feb1, err)
	}
	if !IsMinuteAligned(a) {
		t.Error("midnight must be minute-aligned")
	}
	skewed := a.Add(90 * time.Second)
	if IsMinuteAligned(skewed) {
		t.Error("00:01:30 must not be minute-aligned")
	}
}

func TestBarValidateRules(t *testing.T) {
	open, _ := ParseUTC("2026-01-01T00:00:00Z")
	end, _ := AddInterval(open, IntervalPT1M)
	good := &Bar{
		SeriesID: "series_1", OpenTime: open, EndExclusive: end,
		Open: "100.0", High: "101.0", Low: "99.0", Close: "100.5",
		Volume: "1.5", Turnover: "",
		Presence: map[string]Presence{
			"open": Present, "high": Present, "low": Present, "close": Present,
			"volume": Present, "turnover": Missing, // separate Feldbefund (02 Orakel)
		},
		Final: true,
	}
	if err := good.Validate(IntervalPT1M); err != nil {
		t.Fatalf("valid bar rejected: %v", err)
	}
	bad := *good
	bad.High = "99.5" // high < close violates OHLCV
	if err := bad.Validate(IntervalPT1M); err == nil {
		t.Error("OHLCV violation must fail")
	}
	bad = *good
	bad.Volume = "-1"
	if err := bad.Validate(IntervalPT1M); err == nil {
		t.Error("negative volume must fail")
	}
	bad = *good
	bad.EndExclusive = end.Add(time.Minute)
	if err := bad.Validate(IntervalPT1M); err == nil {
		t.Error("wrong endExclusive must fail")
	}
}

func TestErrorHTTPStatusMapping(t *testing.T) {
	cases := map[ErrorCode]int{
		ErrInvalidInput: 400, ErrUnauthenticated: 401, ErrForbidden: 403,
		ErrNotFound: 404, ErrStalePlan: 409, ErrExpired: 410, ErrLimit: 413,
		ErrUnavailable: 422, ErrQualityGate: 422, ErrRateLimited: 429,
		ErrProviderDown: 503, ErrStorageBlocked: 503,
	}
	for code, want := range cases {
		if got := code.HTTPStatus(); got != want {
			t.Errorf("%s.HTTPStatus() = %d, want %d", code, got, want)
		}
	}
}
