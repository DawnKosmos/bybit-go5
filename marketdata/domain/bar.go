package domain

import "time"

// Field presence for one market-data row (02-daten.md): fehlend, explizit
// null und numerisch null sind drei verschiedene Zustaende.
type Presence uint8

const (
	Present Presence = iota
	Missing
	Null
)

// Bar is the canonical minute-bar row (02-daten.md "Zeit, Werte und
// Identitaet"). Prices/quantities stay exact decimal strings; a missing or
// null turnover is carried by its Presence, never by a zero value.
type Bar struct {
	SeriesID          string              `json:"seriesId"`
	OpenTime          time.Time           `json:"openTime"`
	EndExclusive      time.Time           `json:"endExclusive"`
	Open              string              `json:"open"`
	High              string              `json:"high"`
	Low               string              `json:"low"`
	Close             string              `json:"close"`
	Volume            string              `json:"volume"`
	Turnover          string              `json:"turnover"`
	Presence          map[string]Presence `json:"presence"`
	Final             bool                `json:"final"`
	InstrumentVersion int64               `json:"instrumentVersion"`
	RawRef            string              `json:"rawRef"`
	RowPos            int64               `json:"rowPos"`
}

// Validate checks the bar invariants of 02/04: aligned open, endExclusive
// equals open+interval, canonical decimals, OHLCV ordering, volume >= 0.
func (b *Bar) Validate(iv Interval) error {
	if err := RequireID("seriesId", b.SeriesID); err != nil {
		return err
	}
	if !IsMinuteAligned(b.OpenTime) && iv == IntervalPT1M {
		return InvalidInput("openTime", "PT1M bar open must be minute-aligned")
	}
	end, err := AddInterval(b.OpenTime, iv)
	if err != nil {
		return err
	}
	if !b.EndExclusive.Equal(end) {
		return InvalidInput("endExclusive", "endExclusive must equal openTime+interval")
	}
	for name, v := range map[string]string{
		"open": b.Open, "high": b.High, "low": b.Low, "close": b.Close,
		"volume": b.Volume, "turnover": b.Turnover,
	} {
		p := b.Presence[name]
		if p == Present {
			if _, err := CanonicalDecimal(v); err != nil {
				return InvalidInput(name, "price/quantity must be an exact decimal string")
			}
		} else if v != "" {
			return InvalidInput(name, "value must be empty when presence is missing/null")
		}
	}
	if b.Presence["volume"] == Present && !DecimalGE(b.Volume, "0") {
		return InvalidInput("volume", "volume must be >= 0")
	}
	if b.Presence["open"] == Present && b.Presence["high"] == Present &&
		b.Presence["low"] == Present && b.Presence["close"] == Present {
		// OHLCV rule (04): low <= min(open,close) <= max(open,close) <= high.
		loOK := DecimalLE(b.Low, b.Open) && DecimalLE(b.Low, b.Close)
		hiOK := DecimalGE(b.High, b.Open) && DecimalGE(b.High, b.Close)
		if !loOK || !hiOK {
			return InvalidInput("ohlcv", "low <= open,close <= high violated")
		}
	}
	return nil
}
