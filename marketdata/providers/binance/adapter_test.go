package binance

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func fixedNow() time.Time {
	t, _ := domain.ParseUTC("2026-01-01T00:10:00Z")
	return t
}

func fixtureServer(t *testing.T, payloads map[string]string, seenQuery *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seenQuery != nil {
			*seenQuery = r.URL.RawQuery
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Date", "Thu, 01 Jan 2026 00:10:00 GMT")
		p, ok := payloads[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"code":-1000,"msg":"unknown path"}`)
			return
		}
		_, _ = io.WriteString(w, p)
	}))
}

// Binance wire rows: [openTime, open, high, low, close, volume,
// closeTime, quoteVolume, trades, takerBuyBase, takerBuyQuote, ignore]
const klinePayload = `[[1767225660000,"101","102","100.5","101.5","1.5",1767225719999,"152.25",7,"1","101.5","0"],
[1767225600000,"100","101","99","100.5","1.25",1767225659999,"125.625",5,"0.8","80.4","0"],
[1767225540000,"99","100","98","99.5","1",1767225599999,"99.5",3,"0.5","49.75","0"]]`

func TestB2KlinesMappingCaptureRepeat(t *testing.T) {
	var query string
	srv := fixtureServer(t, map[string]string{"/api/v3/klines": klinePayload}, &query)
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, Now: fixedNow}
	start := time.UnixMilli(1767225600000).UTC()
	end := time.UnixMilli(1767225720000).UTC()
	bars, capb, err := a.FetchKlines(context.Background(), "series_binance_1", "BTCUSDT", start, end)
	if err != nil {
		t.Fatal(err)
	}
	if string(capb.Body) != klinePayload {
		t.Fatal("capture must be byte-exact")
	}
	// Inclusive-end translation and overhang row (before start) excluded.
	if !strings.Contains(query, "endTime=1767225719999") {
		t.Fatalf("half-open end translation missing: %q", query)
	}
	if len(bars) != 2 || bars[0].Open != "100" || bars[1].Close != "101.5" {
		t.Fatalf("klines mapping wrong: %+v", bars)
	}
	if bars[0].Turnover != "125.625" || bars[0].Presence["turnover"] != domain.Present {
		t.Fatalf("turnover (quote volume) wrong: %+v", bars[0])
	}
	if !bars[0].Final {
		t.Fatal("bar ending before fixed now must be Final")
	}
	// Wiederholungstest (06 B2): same window again -> identical bars.
	bars2, _, err := a.FetchKlines(context.Background(), "series_binance_1", "BTCUSDT", start, end)
	if err != nil {
		t.Fatal(err)
	}
	if len(bars2) != len(bars) {
		t.Fatalf("repeat crawl diverged: %d vs %d bars", len(bars2), len(bars))
	}
	for i := range bars {
		if bars2[i].OpenTime != bars[i].OpenTime || bars2[i].Close != bars[i].Close ||
			bars2[i].Volume != bars[i].Volume || bars2[i].Turnover != bars[i].Turnover {
			t.Fatalf("repeat crawl bar %d differs: %+v vs %+v", i, bars2[i], bars[i])
		}
	}
	// JobFetcher port (worker path) returns the same materialization.
	fp, err := a.FetchPage(context.Background(), "series_binance_1", "BTCUSDT", start, end)
	if err != nil {
		t.Fatal(err)
	}
	if len(fp.Bars) != 2 || string(fp.Raw) != klinePayload || fp.StatusCode != 200 {
		t.Fatalf("FetchPage port wrong: bars=%d status=%d", len(fp.Bars), fp.StatusCode)
	}
}

func TestB2AggTradesAndDepth(t *testing.T) {
	trades := `[{"a":1001,"p":"101","q":"0.5","f":10,"l":12,"T":1767225660000,"m":true,"M":true},
	{"a":1000,"p":"100","q":"1","f":8,"l":9,"T":1767225600000,"m":false,"M":false},
	{"a":1001,"p":"101","q":"0.5","f":10,"l":12,"T":1767225660000,"m":true,"M":true}]`
	depth := `{"lastUpdateId":4242,"bids":[["100","1.5"],["99","2"]],"asks":[["101","1"]]}`
	srv := fixtureServer(t, map[string]string{
		"/api/v3/aggTrades": trades,
		"/api/v3/depth":     depth,
	}, nil)
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, Now: fixedNow}
	out, _, err := a.FetchAggTrades(context.Background(), "series_binance_1", "BTCUSDT", 1767225600000, 1767225720000, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].ExecID != "1000" || out[0].Side != "Buy" || out[1].Side != "Sell" {
		t.Fatalf("aggTrades dedupe/side mapping wrong: %+v", out)
	}
	book, _, err := a.FetchDepth(context.Background(), "series_binance_1", "BTCUSDT", 100)
	if err != nil {
		t.Fatal(err)
	}
	if book.UpdateID != 4242 || len(book.Bids) != 2 || book.Bids[0].Price != "100" {
		t.Fatalf("depth mapping wrong: %+v", book)
	}
	if book.Time.Format("15:04:05") != "00:10:00" {
		t.Fatalf("depth time must come from Date header: %v", book.Time)
	}
}

func TestB2InstrumentsAndInventory(t *testing.T) {
	ex := `{"symbols":[{"symbol":"ETHUSDT","status":"TRADING"},{"symbol":"BTCUSDT","status":"TRADING"}]}`
	srv := fixtureServer(t, map[string]string{"/api/v3/exchangeInfo": ex}, nil)
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, Now: fixedNow}
	items, err := a.SpotInstruments()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Symbol != "BTCUSDT" || items[0].InstrumentID != "instr_binance_BTCUSDT" {
		t.Fatalf("instruments wrong: %+v", items)
	}
	if items[0].ListingEpoch != "" {
		t.Fatal("listing epoch must stay unknown-not-guessed")
	}
	if len(a.StaticFieldCatalog()) != 7 {
		t.Fatalf("field catalog=%d", len(a.StaticFieldCatalog()))
	}
	rows := Inventory("b2-2026-12-25")
	counts := InventoryCounts(rows)
	if counts["offline-bedient"] != 3 {
		t.Fatalf("3 served rows expected: %v", counts)
	}
	for _, r := range rows {
		if r.LiveStatus != "NOT_RUN" && liveEvidence[r.CapabilityID] == "" {
			t.Fatalf("live PASS without evidence: %+v", r)
		}
		if !strings.HasPrefix(r.CapabilityID, "binance.") {
			t.Fatalf("capability id must carry provider namespace: %+v", r)
		}
	}
}
