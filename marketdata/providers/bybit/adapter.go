package bybit

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	bybitclient "github.com/DawnKosmos/bybit-go5"
	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/models"
)

// WHY: Dieser Adapter ist die einzige Bybit-Grenze des Dienstes (01):
// Endpoint-Zuordnung, Pagination und Decoder. UI, Planner und Export
// kennen den Provider nicht; ein zweiter Provider implementiert dieselben
// Ports ohne UI-Sonderfall (B2).
const (
	SpotBarsCapabilityID = "bybit.spot.bars.pt1m"
	SpotInstrumentsURL   = "https://api.bybit.com"
	DefaultPageLimit     = 200
)

// Adapter is the configured spot-bars adapter. BaseURL is injectable so
// offline tests run against a local httptest server (A3 fixture path);
// production wiring passes the public endpoint (no account, no debug).
type Adapter struct {
	BaseURL string
	Now     func() time.Time
	// RetrySleep is injectable so retry tests run without real waits.
	// WHY nil=time.Sleep: production backoff stays visible in code below.
	RetrySleep func(time.Duration)
	// Category selects the kline product type. WHY empty=spot: existing
	// constructions keep working, while B1 derivatives bars (linear/
	// inverse) reuse the identical kline contract via Category:"linear".
	Category string
}

func (a *Adapter) category() string {
	if a.Category == "" {
		return "spot"
	}
	return a.Category
}

func (a *Adapter) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now().UTC()
}

// Page is one decoded provider page plus its raw capture.
// Overhanging rows stay in Capture.Body but never in Bars (02 F7).
type Page struct {
	Bars      []domain.Bar `json:"bars"`
	Capture   Capture      `json:"capture"`
	Overhang  int          `json:"overhang"`
	NextEndMS int64        `json:"nextEndMs,omitempty"` // oldest open - 1ms when page was full
	RawRows   int          `json:"rawRows"`
}

// FetchSpotKlinePage fetches one backward page of spot PT1M bars for the
// half-open range [start,end). It translates to Bybit's inclusive
// millisecond bounds [start, end-1ms] (02 F7, boundary-fixture verified
// in tests; a live probe remains a separate gate).
//
// LIMITATION (documented, 01 F2): the root client builds requests without
// a context (client.go GET). Cancellation is honoured by the capture
// transport before dispatch and by the 30s client timeout during the call.
func (a *Adapter) FetchSpotKlinePage(ctx context.Context, seriesID, symbol string, start, end time.Time) (Page, error) {
	var page Page
	if err := domain.RequireID("seriesId", seriesID); err != nil {
		return page, err
	}
	if symbol == "" || strings.ContainsAny(symbol, " \t/") {
		return page, domain.InvalidInput("symbol", "symbol must be a plain instrument symbol")
	}
	r := domain.Range{Start: start.UTC(), End: end.UTC()}
	if err := r.Validate(); err != nil {
		return page, err
	}
	tr := &CaptureTransport{}
	hc := NewCaptureClient(ctx, tr)
	cl, err := bybitclient.New(hc, a.BaseURL, nil, false)
	if err != nil {
		return page, err
	}
	resp, err := cl.GetMarketKline(models.GetMarketKlineRequest{
		Category: a.category(),
		Symbol:   symbol,
		Interval: "1",
		Start:    start.UnixMilli(),
		End:      end.Add(-time.Millisecond).UnixMilli(),
		Limit:    DefaultPageLimit,
	})
	page.Capture = tr.Capture
	if tr.Capture.Incomplete {
		return page, fmt.Errorf("capture incomplete: body exceeds %d bytes (prefix secured, no complete evidence)", MaxCaptureBody)
	}
	if err != nil {
		return page, statusFailure("bybit kline page", tr.Capture, err)
	}
	if ctx.Err() != nil {
		return page, ctx.Err()
	}
	page.RawRows = len(resp.List)
	byOpen := map[int64]domain.Bar{}
	now := a.now()
	for pos, row := range resp.List {
		bar, _, err := mapKlineRow(seriesID, row, int64(pos), now)
		if err != nil {
			return page, fmt.Errorf("row %d mapping locked (raw capture retained): %w", pos, err)
		}
		inRange := !bar.OpenTime.Before(r.Start) && bar.OpenTime.Before(r.End)
		if !inRange {
			page.Overhang++
			continue
		}
		key := bar.OpenTime.UnixMilli()
		if prev, dup := byOpen[key]; dup {
			if prev.Open != bar.Open || prev.Close != bar.Close || prev.High != bar.High ||
				prev.Low != bar.Low || prev.Volume != bar.Volume {
				return page, fmt.Errorf("conflicting duplicate for openTime %s: revision handling belongs to snapshot layer (A4)", domain.FormatUTC(bar.OpenTime))
			}
			continue // identical content: one event, multiple observations (02)
		}
		byOpen[key] = bar
	}
	keys := make([]int64, 0, len(byOpen))
	for k := range byOpen {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	for _, k := range keys {
		page.Bars = append(page.Bars, byOpen[k])
	}
	if len(resp.List) >= DefaultPageLimit && len(keys) > 0 {
		page.NextEndMS = keys[0] - 1
	}
	return page, nil
}

func mapKlineRow(seriesID string, row []string, pos int64, now time.Time) (domain.Bar, bool, error) {
	var bar domain.Bar
	if len(row) < 6 {
		return bar, false, fmt.Errorf("kline row has %d fields, need >= 6", len(row))
	}
	ms, err := strconv.ParseInt(row[0], 10, 64)
	if err != nil {
		return bar, false, fmt.Errorf("openTime %q not int64 ms", row[0])
	}
	open := time.UnixMilli(ms).UTC()
	end, err := domain.AddInterval(open, domain.IntervalPT1M)
	if err != nil {
		return bar, false, err
	}
	bar = domain.Bar{
		SeriesID:     seriesID,
		OpenTime:     open,
		EndExclusive: end,
		Final:        !end.After(now),
		RowPos:       pos,
		Presence:     map[string]domain.Presence{},
	}
	names := []string{"open", "high", "low", "close", "volume", "turnover"}
	vals := []*string{&bar.Open, &bar.High, &bar.Low, &bar.Close, &bar.Volume, &bar.Turnover}
	for i, name := range names {
		if i+1 >= len(row) {
			bar.Presence[name] = domain.Missing
			continue
		}
		raw := row[i+1]
		if raw == "" {
			bar.Presence[name] = domain.Missing
			continue
		}
		canon, err := domain.CanonicalDecimal(raw)
		if err != nil {
			return bar, false, fmt.Errorf("field %s: %w", name, err)
		}
		*vals[i] = canon
		bar.Presence[name] = domain.Present
	}
	if err := bar.Validate(domain.IntervalPT1M); err != nil {
		return bar, false, err
	}
	return bar, true, nil
}

// SpotInstruments implements app.ProviderPort (instruments_list, A3).
// Spot has no pagination or launch timestamp in the instrument response.
func (a *Adapter) SpotInstruments() ([]app.InstrumentInfo, error) {
	// WHY retry only transport failures (no HTTP status): the live
	// api.bybit.com endpoint intermittently aborts TLS with EOF
	// (observed 2026-12-29: 2/5 calls, otherwise identical requests
	// succeed) and the dashboard issues this list once with retry:false,
	// so one EOF emptied the whole instrument list. HTTP-status errors
	// are definitive and must surface immediately, never hammered.
	const maxAttempts = 3
	sleep := a.RetrySleep
	if sleep == nil {
		sleep = time.Sleep
	}
	var resp *models.GetMarketInstrumentsInfoSpotResponse
	for attempt := 0; attempt < maxAttempts; attempt++ {
		tr := &CaptureTransport{}
		hc := NewCaptureClient(context.Background(), tr)
		cl, err := bybitclient.New(hc, a.BaseURL, nil, false)
		if err != nil {
			return nil, err
		}
		resp, err = cl.GetMarketInstrumentsInfoSpot(models.GetMarketInstrumentsInfoRequest{})
		if err == nil {
			break
		}
		if tr.Capture.StatusCode != 0 || tr.Capture.Incomplete || attempt == maxAttempts-1 {
			return nil, statusFailure("spot instruments", tr.Capture, err)
		}
		// WHY 200ms doubling: EOF aborts are transient CDN resets, not
		// rate limits (no HTTP response to honour Retry-After on).
		sleep(time.Duration(200<<attempt) * time.Millisecond)
	}
	out := make([]app.InstrumentInfo, 0, len(resp.List))
	for _, it := range resp.List {
		out = append(out, app.InstrumentInfo{
			InstrumentID:   "instr_spot_" + it.Symbol,
			Symbol:         it.Symbol,
			MarketType:     "crypto-spot",
			BaseAsset:      it.BaseCoin,
			QuoteAsset:     it.QuoteCoin,
			PriceTick:      it.PriceFilter.TickSize,
			MinOrderAmount: it.LotSizeFilter.MinOrderAmt,
			Status:         it.Status,
			Version:        1,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Symbol < out[j].Symbol })
	return out, nil
}

// FieldCatalog is the static A3 field set for spot bars (02 F8):
// ID = namespace/family/path-encoder v1 over RFC6901-style segments.
// StaticFieldCatalog ist der bisherige FieldCatalog() ohne Parameter.
// WHY Umbenennung: die Registry-Schnittstelle verlangt
// FieldCatalog(capabilityID string) — Go kennt keine Überladung;
// der statische Katalog bleibt unter diesem Namen erhalten.
func (a *Adapter) StaticFieldCatalog() []app.FieldInfo {
	names := []string{"openTime", "open", "high", "low", "close", "volume", "turnover"}
	units := []string{"ms", "quote", "quote", "quote", "quote", "base", "quote"}
	out := make([]app.FieldInfo, 0, len(names))
	for i, n := range names {
		out = append(out, app.FieldInfo{
			FieldID: fmt.Sprintf("bybit/bars/v1/list/%d/%s", i, n),
			Path:    fmt.Sprintf("/result/list/%d/%d", i, i),
			Types:   []string{"string"},
			Unit:    units[i],
			Status:  "selected",
		})
	}
	return out
}

// WHY keine ProviderPort-Assertion mehr: die Registry-Schnittstelle
// (registry.go) ersetzt den Legacy-Port für diesen Adapter.
