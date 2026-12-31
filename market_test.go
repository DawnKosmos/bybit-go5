package bybit

// WHY a local mock: the former test called the live Bybit API. Standard
// tests must be offline and deterministic (task 01).

import (
	"testing"

	"github.com/DawnKosmos/bybit-go5/models"
)

func TestClient_GetMarketOrderbookMock(t *testing.T) {
	srv := mockBybitServer(t)
	cl, err := New(nil, srv.URL, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	res, err := cl.GetMarketOrderbook(models.GetMarketOrderbookRequest{
		Category: "spot",
		Symbol:   "BTCUSDT",
		Limit:    50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.S != "BTCUSDT" {
		t.Fatalf("symbol=%q want BTCUSDT", res.S)
	}
	// WHY assert the row shape: the documented payload is
	// [["price","size"],...]; decoding it must not lose the levels (09).
	if len(res.B) != 1 || len(res.B[0]) != 2 || res.B[0][0] != "100" || res.B[0][1] != "1" {
		t.Fatalf("bids=%v want [[100 1]]", res.B)
	}
}
