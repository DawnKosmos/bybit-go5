package bybit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/models"
)

// quoteTime resolves the provider timestamp of a ticker snapshot.
// WHY: ticker items carry no per-item timestamp in the documented
// models; the allowlisted Date header of the captured response is the
// closest provider-side time. Receipt time (a.now) is only the fallback
// and stays distinguishable because adapters never rewrite it into ts.
func (a *Adapter) quoteTime(cap Capture) time.Time {
	if d := cap.Header["Date"]; d != "" {
		if t, err := http.ParseTime(d); err == nil {
			return t.UTC()
		}
	}
	return a.now()
}

// FetchTickers maps one ticker page (spot or linear) to quotes.
// WHY category switch: spot and linear ticker schemas differ (mark/
// index/funding only exist on derivatives); one Quote type with empty
// optional fields keeps the mapping honest (missing, never zero).
func (a *Adapter) FetchTickers(ctx context.Context, category, seriesID, symbol string) ([]domain.Quote, Capture, error) {
	cl, tr, err := a.client(ctx)
	if err != nil {
		return nil, tr.Capture, err
	}
	at := time.Time{}
	mk := func(pos int, bidP, bidS, askP, askS, last, mark, index, fund string) (domain.Quote, error) {
		q := domain.Quote{SeriesID: seriesID, Time: at, RowPos: int64(pos)}
		for dst, src := range map[*string]string{
			&q.BidPrice: bidP, &q.BidSize: bidS, &q.AskPrice: askP, &q.AskSize: askS,
			&q.LastPrice: last, &q.MarkPrice: mark, &q.IndexPrice: index, &q.FundingRate: fund,
		} {
			c, cerr := canon(src)
			if cerr != nil {
				return q, cerr
			}
			*dst = c
		}
		if err := q.Validate(); err != nil {
			return q, err
		}
		return q, nil
	}
	var out []domain.Quote
	switch category {
	case "spot":
		resp, rerr := cl.GetMarketTickersSpot(models.GetMarketTickersRequest{Category: "spot", Symbol: symbol})
		if rerr != nil {
			return nil, tr.Capture, fmt.Errorf("spot tickers failed (status %d): %w", tr.Capture.StatusCode, rerr)
		}
		at = a.quoteTime(tr.Capture)
		for i, it := range resp.List {
			q, merr := mk(i, it.Bid1Price, it.Bid1Size, it.Ask1Price, it.Ask1Size, it.LastPrice, "", "", "")
			if merr != nil {
				return nil, tr.Capture, fmt.Errorf("ticker %d mapping locked (raw capture retained): %w", i, merr)
			}
			q.Turnover24h, _ = canon(it.Turnover24h)
			q.Volume24h, _ = canon(it.Volume24h)
			out = append(out, q)
		}
	case "linear", "inverse":
		resp, rerr := cl.GetMarketTickersLinear(models.GetMarketTickersRequest{Category: category, Symbol: symbol})
		if rerr != nil {
			return nil, tr.Capture, fmt.Errorf("linear tickers failed (status %d): %w", tr.Capture.StatusCode, rerr)
		}
		at = a.quoteTime(tr.Capture)
		for i, it := range resp.List {
			q, merr := mk(i, it.Bid1Price, it.Bid1Size, it.Ask1Price, it.Ask1Size, it.LastPrice, it.MarkPrice, it.IndexPrice, it.FundingRate)
			if merr != nil {
				return nil, tr.Capture, fmt.Errorf("ticker %d mapping locked (raw capture retained): %w", i, merr)
			}
			q.NextFundingTime = it.NextFundingTime
			q.Turnover24h, _ = canon(it.Turnover24h)
			q.Volume24h, _ = canon(it.Volume24h)
			out = append(out, q)
		}
	default:
		return nil, tr.Capture, domain.InvalidInput("category", "ticker category must be spot, linear or inverse")
	}
	if err := checkCapture(tr, "tickers"); err != nil {
		return nil, tr.Capture, err
	}
	return out, tr.Capture, nil
}

// bookWire is the documented orderbook wire shape.
// WHY raw parse instead of the generated model: its B/A element structs
// carry tags like `json:"b[0]"` which cannot decode the wire arrays
// [["price","size"],...]; 01 allows the documented alternative. The
// capture still secures the exact body before this decode (02 F2).
type bookWire struct {
	RetCode int    `json:"retCode"`
	RetMsg  string `json:"retMsg"`
	Result  struct {
		S   string     `json:"s"`
		B   [][]string `json:"b"`
		A   [][]string `json:"a"`
		Ts  int64      `json:"ts"`
		U   int64      `json:"u"`
		Seq int64      `json:"seq"`
		Cts int64      `json:"cts"`
	} `json:"result"`
}

// FetchOrderbook fetches one REST book snapshot with sequence ids.
func (a *Adapter) FetchOrderbook(ctx context.Context, category, seriesID, symbol string, limit int64) (domain.OrderBook, Capture, error) {
	var book domain.OrderBook
	tr := &CaptureTransport{}
	hc := NewCaptureClient(ctx, tr)
	q := url.Values{"category": {category}, "symbol": {symbol}}
	if limit > 0 {
		q.Set("limit", fmt.Sprint(limit))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.BaseURL+"/v5/market/orderbook?"+q.Encode(), nil)
	if err != nil {
		return book, tr.Capture, err
	}
	resp, err := hc.Do(req)
	if resp != nil {
		resp.Body.Close()
	}
	if err != nil {
		return book, tr.Capture, fmt.Errorf("orderbook failed (status %d): %w", tr.Capture.StatusCode, err)
	}
	if err := checkCapture(tr, "orderbook"); err != nil {
		return book, tr.Capture, err
	}
	var wire bookWire
	if err := json.Unmarshal(tr.Capture.Body, &wire); err != nil {
		return book, tr.Capture, fmt.Errorf("orderbook decode locked (raw capture retained): %w", err)
	}
	if wire.RetCode != 0 {
		return book, tr.Capture, fmt.Errorf("orderbook provider error %d: %s", wire.RetCode, wire.RetMsg)
	}
	levels := func(rows [][]string) ([]domain.BookLevel, error) {
		out := make([]domain.BookLevel, 0, len(rows))
		for i, row := range rows {
			if len(row) < 2 {
				return nil, fmt.Errorf("book level %d has %d fields, need >= 2", i, len(row))
			}
			p, cerr := canon(row[0])
			if cerr != nil {
				return nil, cerr
			}
			s, cerr := canon(row[1])
			if cerr != nil {
				return nil, cerr
			}
			out = append(out, domain.BookLevel{Price: p, Size: s})
		}
		return out, nil
	}
	bids, err := levels(wire.Result.B)
	if err != nil {
		return book, tr.Capture, err
	}
	asks, err := levels(wire.Result.A)
	if err != nil {
		return book, tr.Capture, err
	}
	book = domain.OrderBook{SeriesID: seriesID, Time: time.UnixMilli(wire.Result.Ts).UTC(),
		UpdateID: wire.Result.U, Seq: wire.Result.Seq, Bids: bids, Asks: asks}
	if wire.Result.Cts != 0 {
		book.Cts = time.UnixMilli(wire.Result.Cts).UTC()
	}
	if err := book.Validate(); err != nil {
		return book, tr.Capture, fmt.Errorf("orderbook mapping locked (raw capture retained): %w", err)
	}
	return book, tr.Capture, nil
}

// FetchFundingHistory maps one funding-history window, ascending.
func (a *Adapter) FetchFundingHistory(ctx context.Context, category, seriesID, symbol string, startMS, endMS, limit int64) ([]domain.FundingPoint, Capture, error) {
	cl, tr, err := a.client(ctx)
	if err != nil {
		return nil, tr.Capture, err
	}
	resp, err := cl.GetMarketFundingHistory(models.GetMarketFundingHistoryRequest{
		Category: category, Symbol: symbol, StartTime: startMS, EndTime: endMS, Limit: limit,
	})
	if err != nil {
		return nil, tr.Capture, fmt.Errorf("funding history failed (status %d): %w", tr.Capture.StatusCode, err)
	}
	if err := checkCapture(tr, "funding history"); err != nil {
		return nil, tr.Capture, err
	}
	out := make([]domain.FundingPoint, 0, len(resp.List))
	for pos, row := range resp.List {
		at, perr := parseMS(row.FundingRateTimestamp)
		if perr != nil {
			return nil, tr.Capture, fmt.Errorf("funding %d: %w", pos, perr)
		}
		rate, cerr := canon(row.FundingRate)
		if cerr != nil {
			return nil, tr.Capture, fmt.Errorf("funding %d rate: %w", pos, cerr)
		}
		p := domain.FundingPoint{SeriesID: seriesID, Time: at, Rate: rate, RowPos: int64(pos)}
		if err := p.Validate(); err != nil {
			return nil, tr.Capture, fmt.Errorf("funding %d mapping locked (raw capture retained): %w", pos, err)
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.Before(out[j].Time) })
	return out, tr.Capture, nil
}

// FetchOpenInterest maps one open-interest page plus its next cursor.
// WHY cursor returned opaquely: paging state belongs to the caller/job
// checkpoint (02), the adapter only translates the wire cursor.
func (a *Adapter) FetchOpenInterest(ctx context.Context, category, seriesID, symbol, intervalTime string, startMS, endMS, limit int64, cursor string) ([]domain.OpenInterestPoint, string, Capture, error) {
	cl, tr, err := a.client(ctx)
	if err != nil {
		return nil, "", tr.Capture, err
	}
	resp, err := cl.GetMarketOpenInterest(models.GetMarketOpenInterestRequest{
		Category: category, Symbol: symbol, IntervalTime: intervalTime,
		StartTime: startMS, EndTime: endMS, Limit: limit, Cursor: cursor,
	})
	if err != nil {
		return nil, "", tr.Capture, fmt.Errorf("open interest failed (status %d): %w", tr.Capture.StatusCode, err)
	}
	if err := checkCapture(tr, "open interest"); err != nil {
		return nil, "", tr.Capture, err
	}
	out := make([]domain.OpenInterestPoint, 0, len(resp.List))
	for pos, row := range resp.List {
		at, perr := parseMS(row.Timestamp)
		if perr != nil {
			return nil, "", tr.Capture, fmt.Errorf("open interest %d: %w", pos, perr)
		}
		v, cerr := canon(row.OpenInterest)
		if cerr != nil {
			return nil, "", tr.Capture, fmt.Errorf("open interest %d value: %w", pos, cerr)
		}
		p := domain.OpenInterestPoint{SeriesID: seriesID, Time: at, Value: v, RowPos: int64(pos)}
		if err := p.Validate(); err != nil {
			return nil, "", tr.Capture, fmt.Errorf("open interest %d mapping locked (raw capture retained): %w", pos, err)
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.Before(out[j].Time) })
	return out, resp.NextPageCursor, tr.Capture, nil
}
