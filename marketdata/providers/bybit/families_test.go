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

// familyServer serves path->payload fixtures (B1 offline proof per
// family; never a live claim). Date header is a fixed provider time so
// quote timestamps are deterministic.
func familyServer(t *testing.T, payloads map[string]string, seenQuery *string) *httptest.Server {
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
			_, _ = io.WriteString(w, `{"retCode":10001,"retMsg":"unknown path"}`)
			return
		}
		_, _ = io.WriteString(w, p)
	}))
}

const tradePayload = `{"retCode":0,"retMsg":"OK","result":{"category":"spot","list":[
	{"execId":"e2","symbol":"BTCUSDT","price":"102","size":"0.5","side":"Buy","time":"1767225660000","isBlockTrade":false},
	{"execId":"e1","symbol":"BTCUSDT","price":"101","size":"1","side":"Sell","time":"1767225600000","isBlockTrade":false},
	{"execId":"e2","symbol":"BTCUSDT","price":"102","size":"0.5","side":"Buy","time":"1767225660000","isBlockTrade":false}
]}}`

func TestB1RecentTradesDedupeSort(t *testing.T) {
	srv := familyServer(t, map[string]string{"/v5/market/recent-trade": tradePayload}, nil)
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, Now: fixedNow}
	trades, capb, err := a.FetchRecentTrades(context.Background(), "spot", "series_1", "BTCUSDT", 60)
	if err != nil {
		t.Fatal(err)
	}
	if string(capb.Body) != tradePayload {
		t.Fatal("capture must be byte-exact")
	}
	if len(trades) != 2 || trades[0].ExecID != "e1" || trades[1].ExecID != "e2" {
		t.Fatalf("dedupe+ascending expected e1,e2 got %+v", trades)
	}
	if trades[0].Side != "Sell" || trades[1].Size != "0.5" {
		t.Fatalf("mapping wrong: %+v", trades)
	}
}

func TestB1RecentTradesConflictLocks(t *testing.T) {
	bad := `{"retCode":0,"retMsg":"OK","result":{"category":"spot","list":[
	{"execId":"e1","symbol":"BTCUSDT","price":"101","size":"1","side":"Sell","time":"1767225600000"},
	{"execId":"e1","symbol":"BTCUSDT","price":"999","size":"1","side":"Sell","time":"1767225600000"}]}}`
	srv := familyServer(t, map[string]string{"/v5/market/recent-trade": bad}, nil)
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, Now: fixedNow}
	if _, _, err := a.FetchRecentTrades(context.Background(), "spot", "series_1", "BTCUSDT", 60); err == nil ||
		!strings.Contains(err.Error(), "conflicting duplicate") {
		t.Fatalf("conflicting execId must lock mapping, err=%v", err)
	}
}

func TestB1TickersSpotLinear(t *testing.T) {
	spot := `{"retCode":0,"result":{"category":"spot","list":[{"symbol":"BTCUSDT","bid1Price":"100","bid1Size":"1","ask1Price":"101","ask1Size":"2","lastPrice":"100.5","turnover24h":"1000","volume24h":"10"}]}}`
	linear := `{"retCode":0,"result":{"category":"linear","list":[{"symbol":"BTCUSDT","lastPrice":"100.5","indexPrice":"100.4","markPrice":"100.6","bid1Price":"100","bid1Size":"1","ask1Price":"101","ask1Size":"2","fundingRate":"0.0001","nextFundingTime":"1767229200000","turnover24h":"2000","volume24h":"20"}]}}`
	srv := familyServer(t, map[string]string{
		"/v5/market/tickers": spot, // path same; category is query-driven
	}, nil)
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, Now: fixedNow}
	quotes, _, err := a.FetchTickers(context.Background(), "spot", "series_1", "BTCUSDT")
	if err != nil {
		t.Fatal(err)
	}
	if len(quotes) != 1 || quotes[0].BidPrice != "100" || quotes[0].MarkPrice != "" {
		t.Fatalf("spot quote wrong: %+v", quotes)
	}
	if quotes[0].Time.Format("15:04:05") != "00:10:00" {
		t.Fatalf("quote time must come from provider Date header: %v", quotes[0].Time)
	}
	// Linear needs its own server because the fixture path is identical.
	srv2 := familyServer(t, map[string]string{"/v5/market/tickers": linear}, nil)
	defer srv2.Close()
	a2 := &Adapter{BaseURL: srv2.URL, Now: fixedNow}
	quotes, _, err = a2.FetchTickers(context.Background(), "linear", "series_1", "BTCUSDT")
	if err != nil {
		t.Fatal(err)
	}
	if len(quotes) != 1 || quotes[0].MarkPrice != "100.6" || quotes[0].FundingRate != "0.0001" {
		t.Fatalf("linear quote wrong: %+v", quotes)
	}
}

func TestB1OrderbookRawArrays(t *testing.T) {
	payload := `{"retCode":0,"retMsg":"OK","result":{"s":"BTCUSDT","b":[["100","1.5"],["99","2"]],"a":[["101","1"],["102.5","3"]],"ts":1767225600000,"u":424242,"seq":77,"cts":1767225599999}}`
	srv := familyServer(t, map[string]string{"/v5/market/orderbook": payload}, nil)
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, Now: fixedNow}
	book, capb, err := a.FetchOrderbook(context.Background(), "spot", "series_1", "BTCUSDT", 25)
	if err != nil {
		t.Fatal(err)
	}
	if string(capb.Body) != payload {
		t.Fatal("capture must be byte-exact")
	}
	if book.UpdateID != 424242 || book.Seq != 77 || len(book.Bids) != 2 || book.Asks[1].Price != "102.5" {
		t.Fatalf("book mapping wrong: %+v", book)
	}
	if book.Cts.UnixMilli() != 1767225599999 {
		t.Fatalf("cts wrong: %v", book.Cts)
	}
}

func TestB1FundingAscendingAndOICursor(t *testing.T) {
	funding := `{"retCode":0,"result":{"category":"linear","list":[
	{"symbol":"BTCUSDT","fundingRate":"0.0002","fundingRateTimestamp":"1767312000000"},
	{"symbol":"BTCUSDT","fundingRate":"0.0001","fundingRateTimestamp":"1767225600000"}]}}`
	oi := `{"retCode":0,"result":{"category":"linear","symbol":"BTCUSDT","list":[
	{"openInterest":"10","timestamp":"1767229200000"},
	{"openInterest":"9.5","timestamp":"1767225600000"}],"nextPageCursor":"cur2"}}`
	srv := familyServer(t, map[string]string{
		"/v5/market/funding/history":  funding,
		"/v5/market/open-interest":    oi,
		"/v5/market/mark-price-kline": `{"retCode":0,"result":{"category":"linear","symbol":"BTCUSDT","list":[["1767225660000","101","102","100","101.5"],["1767225600000","100","101","99","100.5"]]}}`,
		"/v5/market/kline":            `{"retCode":0,"result":{"category":"linear","symbol":"BTCUSDT","list":[["1767225600000","100","101","99","100.5","1","100.5"]]}}`,
	}, nil)
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, Now: fixedNow}
	points, _, err := a.FetchFundingHistory(context.Background(), "linear", "series_1", "BTCUSDT", 0, 0, 200)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 2 || !points[0].Time.Before(points[1].Time) || points[0].Rate != "0.0001" {
		t.Fatalf("funding ascending wrong: %+v", points)
	}
	ois, cursor, _, err := a.FetchOpenInterest(context.Background(), "linear", "series_1", "BTCUSDT", "1h", 0, 0, 50, "")
	if err != nil {
		t.Fatal(err)
	}
	if cursor != "cur2" || len(ois) != 2 || ois[0].Value != "9.5" {
		t.Fatalf("oi mapping/cursor wrong: %+v cursor=%q", ois, cursor)
	}
	// Mark-price kline: volume must stay Missing, never invented.
	start := time.UnixMilli(1767225600000).UTC()
	end := time.UnixMilli(1767225720000).UTC()
	page, err := a.FetchPriceKlinePage(context.Background(), PriceMark, "linear", "series_1", "BTCUSDT", start, end)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Bars) != 2 || page.Bars[0].Presence["volume"] != domain.Missing || page.Bars[0].Close != "100.5" {
		t.Fatalf("mark kline mapping wrong: %+v", page.Bars)
	}
	// Derivatives bars reuse the kline path with category=linear.
	lin := &Adapter{BaseURL: srv.URL, Now: fixedNow, Category: "linear"}
	lpage, err := lin.FetchSpotKlinePage(context.Background(), "series_1", "BTCUSDT", start, end)
	if err != nil {
		t.Fatal(err)
	}
	if len(lpage.Bars) != 1 {
		t.Fatalf("linear bars wrong: %+v", lpage.Bars)
	}
}
