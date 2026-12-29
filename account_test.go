package bybit

// WHY local httptest mocks instead of the former live testnet calls:
// standard tests must run offline, without API keys, deterministic, and
// must never touch a real account (task 01). The mock asserts the exact
// paths the generated client uses and returns documented payloads.

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DawnKosmos/bybit-go5/models"
)

func mockBybitServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v5/account/wallet-balance", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("accountType"); got != "UNIFIED" {
			t.Errorf("accountType=%q want UNIFIED", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"retCode":0,"retMsg":"OK","time":1,"result":{"list":[{"accountType":"UNIFIED","totalEquity":"12.5","coin":[{"coin":"USDT","equity":"12.5","walletBalance":"12.5"}]}]}}`))
	})
	mux.HandleFunc("/v5/account/info", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"retCode":0,"retMsg":"OK","time":1,"result":{"marginMode":"REGULAR_MARGIN","unifiedMarginStatus":5}}`))
	})
	mux.HandleFunc("/v5/market/orderbook", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"retCode":0,"retMsg":"OK","time":1,"result":{"s":"BTCUSDT","b":[["100","1"]],"a":[["101","2"]]}}`))
	})
	mux.HandleFunc("/v5/order/create", func(w http.ResponseWriter, r *http.Request) {
		// WHY assert signing headers here: this handler stands in for the
		// real endpoint; a request without the signed headers must fail.
		if r.Header.Get("X-BAPI-API-KEY") == "" || r.Header.Get("X-BAPI-SIGN") == "" {
			t.Errorf("missing signing headers: %v", r.Header)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"retCode":0,"retMsg":"OK","time":1,"result":{"orderId":"mock-order-1","orderLinkId":"","symbol":"BTCUSDT"}}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func mockClient(t *testing.T, srv *httptest.Server) *Client {
	t.Helper()
	c, err := New(nil, srv.URL, &Account{PublicKey: "test-key", SecretKey: "test-secret"}, false)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestGetAccountWalletBalanceMock(t *testing.T) {
	c := mockClient(t, mockBybitServer(t))
	resp, err := c.GetAccountWalletBalance(models.GetAccountWalletBalanceRequest{AccountType: "UNIFIED", Coin: "USDT"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.List) != 1 || resp.List[0].TotalEquity != "12.5" {
		t.Fatalf("unexpected resp %+v", resp)
	}
}

func TestGetAccountInfoMock(t *testing.T) {
	c := mockClient(t, mockBybitServer(t))
	resp, err := c.GetAccountInfo(models.GetAccountInfoRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.MarginMode != "REGULAR_MARGIN" {
		t.Fatalf("marginMode=%q", resp.MarginMode)
	}
}
