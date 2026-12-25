package bybit

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	bybitclient "github.com/DawnKosmos/bybit-go5"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/models"
)

// B1 REST families (06 B1: Bars, Trades, Quotes, Buch, Derivate).
// WHY capture-first like adapter.go: every method returns the exact raw
// body (Capture) before typed decoding, so unknown fields stay in the
// raw object and a locked mapping never loses evidence (02 F2/F5).

func (a *Adapter) client(ctx context.Context) (*bybitclient.Client, *CaptureTransport, error) {
	tr := &CaptureTransport{}
	hc := NewCaptureClient(ctx, tr)
	cl, err := bybitclient.New(hc, a.BaseURL, nil, false)
	return cl, tr, err
}

func parseMS(s string) (time.Time, error) {
	ms, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("timestamp %q not int64 ms", s)
	}
	return time.UnixMilli(ms).UTC(), nil
}

func canon(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	return domain.CanonicalDecimal(s)
}

func checkCapture(tr *CaptureTransport, what string) error {
	if tr.Capture.Incomplete {
		return fmt.Errorf("capture incomplete for %s: body exceeds %d bytes (prefix secured, no complete evidence)", what, MaxCaptureBody)
	}
	return nil
}

// PricePageKind selects which price-kline endpoint a FetchPriceKlinePage
// call uses. WHY typed constants: mark/index/premium are different
// price kinds (02 capability binds Preisart), never interchangeable.
const (
	PriceMark    = "mark"
	PriceIndex   = "index"
	PricePremium = "premium"
)

// FetchPriceKlinePage fetches one backward page of mark/index/premium
// price bars (5-field rows: time, open, high, low, close; no volume).
// Volume/turnover stay Missing in the Presence map — never invented.
func (a *Adapter) FetchPriceKlinePage(ctx context.Context, kind, category, seriesID, symbol string, start, end time.Time) (Page, error) {
	var page Page
	cl, tr, err := a.client(ctx)
	if err != nil {
		return page, err
	}
	req := models.GetMarketMarkPriceKlineRequest{
		Category: category, Symbol: symbol, Interval: "1",
		Start: start.UnixMilli(), End: end.Add(-time.Millisecond).UnixMilli(), Limit: DefaultPageLimit,
	}
	var rows [][]string
	switch kind {
	case PriceMark:
		resp, rerr := cl.GetMarketMarkPriceKline(req)
		if rerr != nil {
			page.Capture = tr.Capture
			return page, fmt.Errorf("mark-price kline failed (status %d): %w", tr.Capture.StatusCode, rerr)
		}
		rows = resp.List
	case PriceIndex:
		resp, rerr := cl.GetMarketIndexPriceKline(models.GetMarketIndexPriceKlineRequest{
			Category: req.Category, Symbol: symbol, Interval: "1",
			Start: req.Start, End: req.End, Limit: DefaultPageLimit,
		})
		if rerr != nil {
			page.Capture = tr.Capture
			return page, fmt.Errorf("index-price kline failed (status %d): %w", tr.Capture.StatusCode, rerr)
		}
		rows = resp.List
	case PricePremium:
		resp, rerr := cl.GetMarketPremiumIndexPriceKline(models.GetMarketPremiumIndexPriceKlineRequest{
			Category: req.Category, Symbol: symbol, Interval: "1",
			Start: req.Start, End: req.End, Limit: DefaultPageLimit,
		})
		if rerr != nil {
			page.Capture = tr.Capture
			return page, fmt.Errorf("premium-index kline failed (status %d): %w", tr.Capture.StatusCode, rerr)
		}
		rows = resp.List
	default:
		return page, domain.InvalidInput("kind", "price kind must be mark, index or premium")
	}
	page.Capture = tr.Capture
	if err := checkCapture(tr, kind+" kline"); err != nil {
		return page, err
	}
	page.RawRows = len(rows)
	now := a.now()
	byOpen := map[int64]domain.Bar{}
	for pos, row := range rows {
		if len(row) < 5 {
			return page, fmt.Errorf("price kline row %d has %d fields, need >= 5 (raw capture retained)", pos, len(row))
		}
		open, err := parseMS(row[0])
		if err != nil {
			return page, fmt.Errorf("price kline row %d: %w", pos, err)
		}
		endEx, err := domain.AddInterval(open, domain.IntervalPT1M)
		if err != nil {
			return page, err
		}
		bar := domain.Bar{SeriesID: seriesID, OpenTime: open, EndExclusive: endEx,
			Final: !endEx.After(now), RowPos: int64(pos), Presence: map[string]domain.Presence{}}
		vals := []*string{&bar.Open, &bar.High, &bar.Low, &bar.Close}
		for i, name := range []string{"open", "high", "low", "close"} {
			c, cerr := canon(row[i+1])
			if cerr != nil {
				return page, fmt.Errorf("price kline row %d field %s: %w", pos, name, cerr)
			}
			*vals[i] = c
			bar.Presence[name] = domain.Present
		}
		bar.Presence["volume"] = domain.Missing
		bar.Presence["turnover"] = domain.Missing
		if err := bar.Validate(domain.IntervalPT1M); err != nil {
			return page, fmt.Errorf("price kline row %d mapping locked (raw capture retained): %w", pos, err)
		}
		if open.Before(start.UTC()) || !open.Before(end.UTC()) {
			page.Overhang++
			continue
		}
		if prev, dup := byOpen[open.UnixMilli()]; dup && prev.Close != bar.Close {
			return page, fmt.Errorf("conflicting duplicate price bar at %s", domain.FormatUTC(open))
		}
		byOpen[open.UnixMilli()] = bar
	}
	keys := make([]int64, 0, len(byOpen))
	for k := range byOpen {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	for _, k := range keys {
		page.Bars = append(page.Bars, byOpen[k])
	}
	if len(rows) >= DefaultPageLimit && len(keys) > 0 {
		page.NextEndMS = keys[0] - 1
	}
	return page, nil
}

// FetchRecentTrades maps one recent-trades page. WHY dedupe here:
// identical execId+content is one event (02), conflicting content for
// the same execId locks the mapping instead of inventing a revision.
func (a *Adapter) FetchRecentTrades(ctx context.Context, category, seriesID, symbol string, limit int64) ([]domain.Trade, Capture, error) {
	cl, tr, err := a.client(ctx)
	if err != nil {
		return nil, tr.Capture, err
	}
	resp, err := cl.GetMarketRecentTrade(models.GetMarketRecentTradeRequest{
		Category: category, Symbol: symbol, Limit: limit,
	})
	if err != nil {
		return nil, tr.Capture, fmt.Errorf("recent trades failed (status %d): %w", tr.Capture.StatusCode, err)
	}
	if err := checkCapture(tr, "recent trades"); err != nil {
		return nil, tr.Capture, err
	}
	byExec := map[string]domain.Trade{}
	for pos, row := range resp.List {
		at, perr := parseMS(row.Time)
		if perr != nil {
			return nil, tr.Capture, fmt.Errorf("trade %d: %w", pos, perr)
		}
		price, cerr := canon(row.Price)
		if cerr != nil {
			return nil, tr.Capture, fmt.Errorf("trade %d price: %w", pos, cerr)
		}
		size, cerr := canon(row.Size)
		if cerr != nil {
			return nil, tr.Capture, fmt.Errorf("trade %d size: %w", pos, cerr)
		}
		t := domain.Trade{SeriesID: seriesID, ExecID: row.ExecId, Time: at, Price: price,
			Size: size, Side: row.Side, Block: row.IsBlockTrade, Seq: row.Seq, RowPos: int64(pos)}
		if err := t.Validate(); err != nil {
			return nil, tr.Capture, fmt.Errorf("trade %d mapping locked (raw capture retained): %w", pos, err)
		}
		if prev, dup := byExec[t.ExecID]; dup {
			if prev.Price != t.Price || prev.Size != t.Size || prev.Time != t.Time || prev.Side != t.Side {
				return nil, tr.Capture, fmt.Errorf("conflicting duplicate execId %s", t.ExecID)
			}
			continue
		}
		byExec[t.ExecID] = t
	}
	out := make([]domain.Trade, 0, len(byExec))
	for _, t := range byExec {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Time.Equal(out[j].Time) {
			return out[i].Time.Before(out[j].Time)
		}
		return out[i].ExecID < out[j].ExecID
	})
	return out, tr.Capture, nil
}
