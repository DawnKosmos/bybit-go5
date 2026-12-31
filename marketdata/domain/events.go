package domain

import "time"

// B1 event families (02-daten.md): trades, quotes/tickers, order book,
// funding and open interest. WHY exact decimal strings like Bar: prices
// and quantities must never pass through binary floats (02 F5), and an
// empty string means "not present in this payload", never numeric zero.

func optDecimal(field, v string) error {
	if v == "" {
		return nil
	}
	if _, err := CanonicalDecimal(v); err != nil {
		return InvalidInput(field, "must be an exact decimal string")
	}
	return nil
}

// Trade is one executed trade (02: native execId is the identity in its
// documented scope; without it, source+sequence+position would be used).
type Trade struct {
	SeriesID string    `json:"seriesId"`
	ExecID   string    `json:"execId"`
	Time     time.Time `json:"time"`
	Price    string    `json:"price"`
	Size     string    `json:"size"`
	Side     string    `json:"side"` // taker side: Buy|Sell
	Block    bool      `json:"blockTrade"`
	Seq      string    `json:"seq,omitempty"`
	RawRef   string    `json:"rawRef"`
	RowPos   int64     `json:"rowPos"`
}

func (t *Trade) Validate() error {
	if err := RequireID("seriesId", t.SeriesID); err != nil {
		return err
	}
	if err := RequireID("execId", t.ExecID); err != nil {
		return err
	}
	if t.Time.IsZero() {
		return InvalidInput("time", "trade time required")
	}
	if err := optDecimal("price", t.Price); err != nil {
		return err
	}
	if err := optDecimal("size", t.Size); err != nil {
		return err
	}
	if t.Price == "" || t.Size == "" {
		return InvalidInput("price/size", "trade price and size required")
	}
	if !DecimalGE(t.Size, "0") {
		return InvalidInput("size", "trade size must be >= 0")
	}
	if t.Side != "Buy" && t.Side != "Sell" {
		return InvalidInput("side", "taker side must be Buy or Sell")
	}
	return nil
}

// Quote is one ticker snapshot at a point in time (02: quotes are events
// with their own receipt/publication times; the adapter fills Time with
// the provider timestamp, never with local receipt time).
type Quote struct {
	SeriesID        string    `json:"seriesId"`
	Time            time.Time `json:"time"`
	BidPrice        string    `json:"bidPrice"`
	BidSize         string    `json:"bidSize"`
	AskPrice        string    `json:"askPrice"`
	AskSize         string    `json:"askSize"`
	LastPrice       string    `json:"lastPrice"`
	MarkPrice       string    `json:"markPrice,omitempty"`
	IndexPrice      string    `json:"indexPrice,omitempty"`
	FundingRate     string    `json:"fundingRate,omitempty"`
	NextFundingTime string    `json:"nextFundingTime,omitempty"`
	Turnover24h     string    `json:"turnover24h,omitempty"`
	Volume24h       string    `json:"volume24h,omitempty"`
	RawRef          string    `json:"rawRef"`
	RowPos          int64     `json:"rowPos"`
}

func (q *Quote) Validate() error {
	if err := RequireID("seriesId", q.SeriesID); err != nil {
		return err
	}
	if q.Time.IsZero() {
		return InvalidInput("time", "quote time required")
	}
	for field, v := range map[string]string{
		"bidPrice": q.BidPrice, "bidSize": q.BidSize, "askPrice": q.AskPrice,
		"askSize": q.AskSize, "lastPrice": q.LastPrice, "markPrice": q.MarkPrice,
		"indexPrice": q.IndexPrice, "fundingRate": q.FundingRate,
		"turnover24h": q.Turnover24h, "volume24h": q.Volume24h,
	} {
		if err := optDecimal(field, v); err != nil {
			return err
		}
	}
	if q.BidPrice != "" && q.AskPrice != "" && !DecimalLE(q.BidPrice, q.AskPrice) {
		return InvalidInput("bidask", "bid must be <= ask in one quote")
	}
	return nil
}

// BookLevel is one price level of an order book snapshot or delta.
type BookLevel struct {
	Price string `json:"price"`
	Size  string `json:"size"` // "0" in a delta means: level removed (stream contract)
}

// OrderBook is a book snapshot (REST) or delta (stream) with the
// provider update id U and cross sequence. WHY both ids kept: U detects
// gaps in the sequenced stream, Seq orders cross-level generation (02).
type OrderBook struct {
	SeriesID string      `json:"seriesId"`
	Time     time.Time   `json:"time"` // provider ts (data generation)
	Cts      time.Time   `json:"cts"`  // matching-engine time, may be zero
	UpdateID int64       `json:"updateId"`
	Seq      int64       `json:"seq"`
	Bids     []BookLevel `json:"bids"`
	Asks     []BookLevel `json:"asks"`
	RawRef   string      `json:"rawRef"`
}

func (b *OrderBook) Validate() error {
	if err := RequireID("seriesId", b.SeriesID); err != nil {
		return err
	}
	if b.Time.IsZero() {
		return InvalidInput("time", "order book time required")
	}
	for _, side := range []struct {
		name   string
		levels []BookLevel
	}{{"bids", b.Bids}, {"asks", b.Asks}} {
		for i, lv := range side.levels {
			if err := optDecimal("price", lv.Price); err != nil {
				return err
			}
			if err := optDecimal("size", lv.Size); err != nil {
				return err
			}
			if lv.Price == "" || lv.Size == "" {
				return InvalidInput(side.name, "level price and size required")
			}
			if !DecimalGE(lv.Size, "0") {
				return InvalidInput("size", "level size must be >= 0")
			}
			_ = i
		}
	}
	return nil
}

// FundingPoint is one funding-rate observation of a derivatives series.
// WHY unit kept by capability, not here: the rate is unitless, but the
// series identity (SeriesID) already binds category and interval.
type FundingPoint struct {
	SeriesID string    `json:"seriesId"`
	Time     time.Time `json:"time"`
	Rate     string    `json:"rate"`
	RawRef   string    `json:"rawRef"`
	RowPos   int64     `json:"rowPos"`
}

func (f *FundingPoint) Validate() error {
	if err := RequireID("seriesId", f.SeriesID); err != nil {
		return err
	}
	if f.Time.IsZero() {
		return InvalidInput("time", "funding time required")
	}
	if f.Rate == "" {
		return InvalidInput("rate", "funding rate required")
	}
	return optDecimal("rate", f.Rate)
}

// OpenInterestPoint is one open-interest observation. WHY no unit field:
// the unit depends on the category (linear: base-coin amount, inverse:
// USD notional) and is part of the capability/series identity (02).
type OpenInterestPoint struct {
	SeriesID string    `json:"seriesId"`
	Time     time.Time `json:"time"`
	Value    string    `json:"value"`
	RawRef   string    `json:"rawRef"`
	RowPos   int64     `json:"rowPos"`
}

func (o *OpenInterestPoint) Validate() error {
	if err := RequireID("seriesId", o.SeriesID); err != nil {
		return err
	}
	if o.Time.IsZero() {
		return InvalidInput("time", "open-interest time required")
	}
	if o.Value == "" {
		return InvalidInput("value", "open interest value required")
	}
	if err := optDecimal("value", o.Value); err != nil {
		return err
	}
	if !DecimalGE(o.Value, "0") {
		return InvalidInput("value", "open interest must be >= 0")
	}
	return nil
}
