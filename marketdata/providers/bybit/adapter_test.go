package bybit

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

// Fixed clock: bars ending at/before 2026-01-01T00:10Z are final.
func fixedNow() time.Time {
	t, _ := domain.ParseUTC("2026-01-01T00:10:00Z")
	return t
}

func klineServer(t *testing.T, payload string, status int, seenQuery *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seenQuery != nil {
			*seenQuery = r.URL.RawQuery
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Ratelimit-Limit", "100")
		w.Header().Set("Set-Cookie", "must-not-be-captured")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, payload)
	}))
}

func TestFetchSpotKlinePageCaptureAndMapping(t *testing.T) {
	// Unsorted page with identical duplicate, one overhang row (before
	// start), one row without turnover, plus unknown fields everywhere.
	payload := `{"retCode":0,"retMsg":"OK","result":{"category":"spot","symbol":"BTCUSDT","list":[
		["1767225900000","102","103","101.5","102.5","2","205"],
		["1767225840000","101","102","100.5","101.5","1.5"],
		["1767225840000","101","102","100.5","101.5","1.5"],
		["1767225540000","99","100","98","99.5","1","99.5"],
		["1767225780000","100.5","101.5","100","101","1.25","126.25"],
		["1767225720000","100","101","99.5","100.5","1.75","176.5","brandNewField"]
	],"unknownTop":42}}`
	var query string
	srv := klineServer(t, payload, 200, &query)
	defer srv.Close()

	a := &Adapter{BaseURL: srv.URL, Now: fixedNow}
	start := time.UnixMilli(1767225600000).UTC()
	end := time.UnixMilli(1767225900000).UTC()
	page, err := a.FetchSpotKlinePage(context.Background(), "series_1", "BTCUSDT", start, end)
	if err != nil {
		t.Fatal(err)
	}
	if string(page.Capture.Body) != payload {
		t.Fatalf("capture must be byte-exact:\n got %q", page.Capture.Body)
	}
	if !strings.Contains(string(page.Capture.Body), "brandNewField") {
		t.Fatal("unknown nested field must survive in raw capture")
	}
	if _, leaked := page.Capture.Header["Set-Cookie"]; leaked {
		t.Fatal("cookie header must never be captured")
	}
	if page.Capture.Header["X-Ratelimit-Limit"] != "100" {
		t.Fatalf("allowlisted rate header missing: %v", page.Capture.Header)
	}
	// Inclusive-end translation: end param = rangeEnd - 1ms (02 F7).
	if !strings.Contains(query, "end=1767225899999") {
		t.Fatalf("inclusive end translation missing in query %q", query)
	}
	if !strings.Contains(query, "category=spot") || !strings.Contains(query, "interval=1") {
		t.Fatalf("query=%q", query)
	}
	if len(page.Bars) != 3 {
		t.Fatalf("bars=%d want 3 unique in-range (overhang=%d raw=%d)", len(page.Bars), page.Overhang, page.RawRows)
	}
	for i := 1; i < len(page.Bars); i++ {
		if !page.Bars[i-1].OpenTime.Before(page.Bars[i].OpenTime) {
			t.Fatalf("bars not ascending at %d", i)
		}
	}
	// Turnover-less row (00:04 position in list order) stays Missing.
	foundMissing := false
	for _, b := range page.Bars {
		if b.Presence["turnover"] == domain.Missing {
			foundMissing = true
		}
		if !b.Final {
			t.Errorf("bar %s must be final at fixedNow", domain.FormatUTC(b.OpenTime))
		}
	}
	if !foundMissing {
		t.Fatal("turnover-less row must carry Missing presence")
	}
	if page.Overhang != 2 {
		t.Fatalf("overhang=%d want 2 (row before start + row at exclusive end)", page.Overhang)
	}
}

func TestFetchSpotKlinePage429Captured(t *testing.T) {
	payload := `{"retCode":10006,"retMsg":"too many visits","result":{}}`
	srv := klineServer(t, payload, 429, nil)
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, Now: fixedNow}
	start := time.UnixMilli(1767225600000).UTC()
	_, err := a.FetchSpotKlinePage(context.Background(), "series_1", "BTCUSDT", start, start.Add(time.Minute))
	if err == nil {
		t.Fatal("429 must surface as error")
	}
}

// WHY hijack-close: it reproduces the live EOF (TLS reset, no HTTP
// status) without depending on api.bybit.com flakiness; the retry must
// recover, while a definitive HTTP 500 must not be retried.
func TestSpotInstrumentsRetriesTransportEOFOnly(t *testing.T) {
	payload := `{"retCode":0,"retMsg":"OK","result":{"category":"spot","list":[{"symbol":"BTCUSDT","status":"Trading"}]}}`
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts <= 2 {
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Fatal("hijacker unavailable")
			}
			conn, _, err := hj.Hijack()
			if err != nil {
				t.Fatal(err)
			}
			_ = conn.Close() // WHY close without response: client sees EOF/status 0
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, payload)
	}))
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, Now: fixedNow, RetrySleep: func(time.Duration) {}}
	items, err := a.SpotInstruments()
	if err != nil {
		t.Fatalf("transient EOF must be retried to success: %v", err)
	}
	if len(items) != 1 || attempts != 3 {
		t.Fatalf("items=%d attempts=%d, want 1 item after 3 attempts", len(items), attempts)
	}
}

func TestSpotInstrumentsAndInventory(t *testing.T) {
	payload := `{"retCode":0,"retMsg":"OK","result":{"category":"spot","list":[
		{"symbol":"BTCUSDT","baseCoin":"BTC","quoteCoin":"USDT","status":"Trading"},
		{"symbol":"ETHUSDT","baseCoin":"ETH","quoteCoin":"USDT","status":"Trading"}
	]}}`
	srv := klineServer(t, payload, 200, nil)
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, Now: fixedNow}
	items, err := a.SpotInstruments()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Symbol != "BTCUSDT" || items[0].ListingEpoch != "" {
		t.Fatalf("items=%+v (listing epoch must stay unknown-not-guessed)", items)
	}
	if len(a.StaticFieldCatalog()) != 7 {
		t.Fatalf("field catalog=%d", len(a.StaticFieldCatalog()))
	}

	docsRoot := "../../../libs/bybit-docs/docs/v5"
	rows, err := BuildInventory(docsRoot, "pinned-e2e33c3707e95acc13d594b074c1e7d43bca5564")
	if err != nil {
		t.Fatalf("inventory from pinned docs: %v", err)
	}
	if len(rows) < 50 {
		t.Fatalf("inventory rows=%d (pinned tree expected)", len(rows))
	}
	// B1 (2026-12-25): 16 served rows (A3 spot bars + 15 B1 specs), each
	// live-probed per family; all document rows stay live NOT_RUN.
	impl := 0
	for _, r := range rows {
		if r.Implementation == "offline-bedient" {
			impl++
			if r.LiveStatus != LiveStatusPass {
				t.Fatalf("served row must carry live evidence: %+v", r)
			}
			if liveEvidence[r.CapabilityID] == "" {
				t.Fatalf("served row without live evidence id: %+v", r)
			}
		}
	}
	if impl != 16 {
		t.Fatalf("16 offline-bedient rows expected (spot bars + 15 B1), got %d", impl)
	}
	counts := InventoryCounts(rows)
	if counts["live:PASS"] != 16 {
		t.Fatalf("16 live-PASS rows expected: %v", counts)
	}
	if counts["live:NOT_RUN"] != len(rows)-16 {
		t.Fatalf("unserved rows must stay live NOT_RUN: %v", counts)
	}
	t.Logf("inventory rows=%d counts=%v", len(rows), counts)
}
