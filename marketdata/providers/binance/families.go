package binance

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// B2 additional families on the same domain types as Bybit (no second
// trade/book model): aggregate trades and depth snapshots map onto
// domain.Trade / domain.OrderBook, so analysis and export treat both
// providers identically (06 B2 common contract).

type aggTradeWire struct {
	AggID      int64  `json:"a"`
	Price      string `json:"p"`
	Quantity   string `json:"q"`
	FirstID    int64  `json:"f"`
	LastID     int64  `json:"l"`
	Timestamp  int64  `json:"T"`
	BuyerMaker bool   `json:"m"`
	BestPrice  bool   `json:"M"`
}

// FetchAggTrades maps one aggregate-trades window [start,end) in ms.
// WHY side from buyerMaker: m=true means the buyer was the maker, so
// the taker sold — the same taker-side semantics as Bybit's "S".
func (a *Adapter) FetchAggTrades(ctx context.Context, seriesID, symbol string, startMS, endMS int64, limit int) ([]domain.Trade, Capture, error) {
	var out []domain.Trade
	q := map[string][]string{
		"symbol":    {symbol},
		"startTime": {fmt.Sprint(startMS)},
		"endTime":   {fmt.Sprint(endMS - 1)}, // inclusive wire bound for half-open range
	}
	if limit > 0 {
		q["limit"] = []string{strconv.Itoa(limit)}
	}
	capb, body, err := a.get(ctx, "/api/v3/aggTrades", q)
	if err != nil {
		return out, capb, err
	}
	var rows []aggTradeWire
	if err := json.Unmarshal(body, &rows); err != nil {
		return out, capb, fmt.Errorf("aggTrades decode locked (raw capture retained): %w", err)
	}
	byID := map[string]domain.Trade{}
	for pos, row := range rows {
		price, cerr := canon(row.Price)
		if cerr != nil {
			return out, capb, fmt.Errorf("aggTrade %d price: %w", pos, cerr)
		}
		size, cerr := canon(row.Quantity)
		if cerr != nil {
			return out, capb, fmt.Errorf("aggTrade %d size: %w", pos, cerr)
		}
		side := "Buy"
		if row.BuyerMaker {
			side = "Sell"
		}
		t := domain.Trade{SeriesID: seriesID, ExecID: strconv.FormatInt(row.AggID, 10),
			Time: time.UnixMilli(row.Timestamp).UTC(), Price: price, Size: size,
			Side: side, RowPos: int64(pos)}
		if err := t.Validate(); err != nil {
			return out, capb, fmt.Errorf("aggTrade %d mapping locked (raw capture retained): %w", pos, err)
		}
		if prev, dup := byID[t.ExecID]; dup {
			if prev.Price != t.Price || prev.Size != t.Size || !prev.Time.Equal(t.Time) || prev.Side != t.Side {
				return out, capb, fmt.Errorf("conflicting duplicate aggTradeId %s", t.ExecID)
			}
			continue
		}
		byID[t.ExecID] = t
	}
	for _, t := range byID {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Time.Equal(out[j].Time) {
			return out[i].Time.Before(out[j].Time)
		}
		return out[i].ExecID < out[j].ExecID
	})
	return out, capb, nil
}

type depthWire struct {
	LastUpdateID int64      `json:"lastUpdateId"`
	Bids         [][]string `json:"bids"`
	Asks         [][]string `json:"asks"`
}

// FetchDepth maps one depth snapshot. WHY time from the Date header:
// the depth payload carries no timestamp; the captured response Date
// is the provider-side time closest to generation (same fallback rule
// as Bybit tickers — receipt time is never rewritten into ts silently
// beyond this documented source).
func (a *Adapter) FetchDepth(ctx context.Context, seriesID, symbol string, limit int) (domain.OrderBook, Capture, error) {
	var book domain.OrderBook
	q := map[string][]string{"symbol": {symbol}}
	if limit > 0 {
		q["limit"] = []string{strconv.Itoa(limit)}
	}
	capb, body, err := a.get(ctx, "/api/v3/depth", q)
	if err != nil {
		return book, capb, err
	}
	var wire depthWire
	if err := json.Unmarshal(body, &wire); err != nil {
		return book, capb, fmt.Errorf("depth decode locked (raw capture retained): %w", err)
	}
	levels := func(rows [][]string) ([]domain.BookLevel, error) {
		out := make([]domain.BookLevel, 0, len(rows))
		for i, row := range rows {
			if len(row) < 2 {
				return nil, fmt.Errorf("depth level %d has %d fields", i, len(row))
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
	bids, err := levels(wire.Bids)
	if err != nil {
		return book, capb, err
	}
	asks, err := levels(wire.Asks)
	if err != nil {
		return book, capb, err
	}
	at := a.now()
	if d := capb.Header["Date"]; d != "" {
		if t, perr := http.ParseTime(d); perr == nil {
			at = t.UTC()
		}
	}
	book = domain.OrderBook{SeriesID: seriesID, Time: at, UpdateID: wire.LastUpdateID, Bids: bids, Asks: asks}
	if err := book.Validate(); err != nil {
		return book, capb, fmt.Errorf("depth mapping locked (raw capture retained): %w", err)
	}
	return book, capb, nil
}
