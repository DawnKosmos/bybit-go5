package binance

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// KlinePage is one decoded Binance kline page plus its raw capture.
// Overhanging rows stay in Capture.Body but never in Bars (02).

type klineRow []json.RawMessage

func (r klineRow) num(i int) (int64, error) {
	if i >= len(r) {
		return 0, fmt.Errorf("kline row has %d fields, need > %d", len(r), i)
	}
	return strconv.ParseInt(strings.TrimSpace(string(r[i])), 10, 64)
}

func (r klineRow) str(i int) (string, error) {
	if i >= len(r) {
		return "", fmt.Errorf("kline row has %d fields, need > %d", len(r), i)
	}
	var s string
	if err := json.Unmarshal(r[i], &s); err == nil {
		return s, nil
	}
	return strings.TrimSpace(string(r[i])), nil
}

// FetchKlines fetches one 1m kline page for [start,end): Binance bounds
// are inclusive milliseconds, so endTime is translated to end-1ms (02
// F7 half-open contract, same rule as the Bybit adapter).
func (a *Adapter) FetchKlines(ctx context.Context, seriesID, symbol string, start, end time.Time) ([]domain.Bar, Capture, error) {
	var bars []domain.Bar
	if err := domain.RequireID("seriesId", seriesID); err != nil {
		return bars, Capture{}, err
	}
	if symbol == "" || strings.ContainsAny(symbol, " \t/") {
		return bars, Capture{}, domain.InvalidInput("symbol", "symbol must be a plain instrument symbol")
	}
	r := domain.Range{Start: start.UTC(), End: end.UTC()}
	if err := r.Validate(); err != nil {
		return bars, Capture{}, err
	}
	q := map[string][]string{
		"symbol":    {symbol},
		"interval":  {"1m"},
		"startTime": {fmt.Sprint(start.UnixMilli())},
		"endTime":   {fmt.Sprint(end.Add(-time.Millisecond).UnixMilli())},
		"limit":     {"1000"},
	}
	capb, body, err := a.get(ctx, "/api/v3/klines", q)
	if err != nil {
		return bars, capb, err
	}
	var rows []klineRow
	if err := json.Unmarshal(body, &rows); err != nil {
		return bars, capb, fmt.Errorf("kline decode locked (raw capture retained): %w", err)
	}
	now := a.now()
	byOpen := map[int64]domain.Bar{}
	for pos, row := range rows {
		if len(row) < 8 {
			return bars, capb, fmt.Errorf("kline row %d has %d fields, need >= 8 (raw capture retained)", pos, len(row))
		}
		openMS, err := row.num(0)
		if err != nil {
			return bars, capb, fmt.Errorf("kline row %d openTime: %w", pos, err)
		}
		open := time.UnixMilli(openMS).UTC()
		if open.Before(r.Start) || !open.Before(r.End) {
			continue // overhang stays raw-only (02)
		}
		endEx, err := domain.AddInterval(open, domain.IntervalPT1M)
		if err != nil {
			return bars, capb, err
		}
		bar := domain.Bar{SeriesID: seriesID, OpenTime: open, EndExclusive: endEx,
			Final: !endEx.After(now), RowPos: int64(pos), Presence: map[string]domain.Presence{}}
		names := []string{"open", "high", "low", "close", "volume", "turnover"}
		vals := []*string{&bar.Open, &bar.High, &bar.Low, &bar.Close, &bar.Volume, &bar.Turnover}
		idx := []int{1, 2, 3, 4, 5, 7} // turnover = quote asset volume (field 7)
		for i, name := range names {
			raw, serr := row.str(idx[i])
			if serr != nil {
				return bars, capb, fmt.Errorf("kline row %d %s: %w", pos, name, serr)
			}
			c, cerr := canon(raw)
			if cerr != nil {
				return bars, capb, fmt.Errorf("kline row %d %s: %w", pos, name, cerr)
			}
			if c == "" {
				bar.Presence[name] = domain.Missing
				continue
			}
			*vals[i] = c
			bar.Presence[name] = domain.Present
		}
		if err := bar.Validate(domain.IntervalPT1M); err != nil {
			return bars, capb, fmt.Errorf("kline row %d mapping locked (raw capture retained): %w", pos, err)
		}
		if prev, dup := byOpen[openMS]; dup {
			if prev.Close != bar.Close || prev.Volume != bar.Volume {
				return bars, capb, fmt.Errorf("conflicting duplicate kline at %s", domain.FormatUTC(open))
			}
			continue
		}
		byOpen[openMS] = bar
	}
	keys := make([]int64, 0, len(byOpen))
	for k := range byOpen {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	for _, k := range keys {
		bars = append(bars, byOpen[k])
	}
	return bars, capb, nil
}

// FetchPage implements app.JobFetcher for the worker (same port as
// Bybit). WHY classification in get(): only the provider knows which
// failures are retryable (429/418, 5xx, timeout) vs terminal.
func (a *Adapter) FetchPage(ctx context.Context, seriesID, symbol string, start, end time.Time) (app.FetchedPage, error) {
	bars, capb, err := a.FetchKlines(ctx, seriesID, symbol, start, end)
	fp := app.FetchedPage{Bars: bars, Raw: capb.Body, StatusCode: capb.StatusCode}
	if err != nil {
		if fe, ok := err.(*app.FetchError); ok {
			return fp, fe
		}
		fe := &app.FetchError{Message: err.Error(), Code: "PROVIDER"}
		if ctx.Err() != nil {
			fe.Retryable, fe.Code = true, "TIMEOUT"
		}
		return fp, fe
	}
	return fp, nil
}

var _ app.JobFetcher = (*Adapter)(nil)

// SpotInstruments implements app.ProviderPort (instruments_list).
// Listing epoch stays empty: exchangeInfo carries no launch time, so
// it remains unknown instead of guessed (same rule as Bybit A3).
func (a *Adapter) SpotInstruments() ([]app.InstrumentInfo, error) {
	_, body, err := a.get(context.Background(), "/api/v3/exchangeInfo", map[string][]string{})
	if err != nil {
		return nil, err
	}
	var ex struct {
		Symbols []struct {
			Symbol     string `json:"symbol"`
			Status     string `json:"status"`
			BaseAsset  string `json:"baseAsset"`
			QuoteAsset string `json:"quoteAsset"`
		} `json:"symbols"`
	}
	if err := json.Unmarshal(body, &ex); err != nil {
		return nil, fmt.Errorf("exchangeInfo decode locked (raw capture retained): %w", err)
	}
	out := make([]app.InstrumentInfo, 0, len(ex.Symbols))
	for _, it := range ex.Symbols {
		out = append(out, app.InstrumentInfo{
			InstrumentID: a.instrumentPrefix() + it.Symbol,
			Symbol:       it.Symbol,
			// WHY Marktart + Basis-/Kurswährung (Provider-Plan P3):
			// exchangeInfo liefert sie belegt; der Planner braucht die
			// bestätigte Spot-Zuordnung für den begrenzten Backfill,
			// das Dashboard für Quellen-/Kartenhinweise.
			MarketType:   "crypto-spot",
			BaseAsset:    it.BaseAsset,
			QuoteAsset:   it.QuoteAsset,
			Status:       it.Status,
			Version:      1,
			ProviderID:   a.providerID(),
			CapabilityID: a.barsCapabilityID(),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Symbol < out[j].Symbol })
	return out, nil
}

// StaticFieldCatalog is the static field set for Binance spot bars
// (02 F8): ID = namespace/family/path-encoder v1; the raw shape is a
// bare array. WHY Umbenennung: die Registry-Schnittstelle verlangt
// FieldCatalog(capabilityID string); Go kennt keine Überladung.
func (a *Adapter) StaticFieldCatalog() []app.FieldInfo {
	names := []string{"openTime", "open", "high", "low", "close", "volume", "turnover"}
	units := []string{"ms", "quote", "quote", "quote", "quote", "base", "quote"}
	out := make([]app.FieldInfo, 0, len(names))
	for i, n := range names {
		out = append(out, app.FieldInfo{
			FieldID: fmt.Sprintf("binance/bars/v1/list/%d/%s", i, n),
			Path:    fmt.Sprintf("/%d", i),
			Types:   []string{"string"},
			Unit:    units[i],
			Status:  "selected",
		})
	}
	return out
}

// WHY keine ProviderPort-Assertion mehr: die Registry-Schnittstelle
// (registry.go) ersetzt den Legacy-Port für diesen Adapter.
