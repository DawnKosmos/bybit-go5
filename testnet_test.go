package bybit

import (
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/models"
)

// TestTestnetOrderLifecycle only uses Bybit's fixed testnet endpoint. It creates
// one uniquely identified post-only limit order and cancels that order alone.
func TestTestnetOrderLifecycle(t *testing.T) {
	if os.Getenv("BYBIT_TESTNET") != "1" {
		t.Skip("set BYBIT_TESTNET=1 to enable the testnet order lifecycle")
	}
	required := []string{"BYBIT_TESTNET_API_KEY", "BYBIT_TESTNET_API_SECRET", "BYBIT_TESTNET_QTY", "BYBIT_TESTNET_PRICE", "BYBIT_TESTNET_AMEND_PRICE"}
	values := map[string]string{}
	for _, name := range required {
		values[name] = os.Getenv(name)
		if values[name] == "" {
			t.Fatalf("%s is required for the testnet lifecycle", name)
		}
	}
	for _, name := range required[2:] {
		number, ok := new(big.Rat).SetString(values[name])
		if !ok || number.Sign() <= 0 {
			t.Fatalf("%s must be a positive decimal", name)
		}
	}
	if values["BYBIT_TESTNET_PRICE"] == values["BYBIT_TESTNET_AMEND_PRICE"] {
		t.Fatal("the amendment price must differ from the placement price")
	}
	category := os.Getenv("BYBIT_TESTNET_CATEGORY")
	if category == "" {
		category = "linear"
	}
	if category != "linear" && category != "spot" {
		t.Fatal("testnet lifecycle supports linear or spot")
	}
	symbol := os.Getenv("BYBIT_TESTNET_SYMBOL")
	if symbol == "" {
		symbol = "BTCUSDT"
	}
	client, err := New(&http.Client{Timeout: 5 * time.Second}, TESTURL, &Account{PublicKey: values["BYBIT_TESTNET_API_KEY"], SecretKey: values["BYBIT_TESTNET_API_SECRET"]}, false)
	if err != nil {
		t.Fatal(err)
	}
	linkID := fmt.Sprintf("go5-test-%d", time.Now().UnixNano())
	// Register cleanup before placement: even an HTTP timeout can leave an order.
	needsCleanup := true
	t.Cleanup(func() {
		if !needsCleanup {
			return
		}
		_, err := client.PostOrderCancel(models.PostOrderCancelRequest{Category: category, Symbol: symbol, OrderLinkId: linkID})
		if err != nil {
			var apiErr *APIError
			if errors.As(err, &apiErr) && (apiErr.Code == 110001 || apiErr.Code == 110008) {
				return
			}
			t.Errorf("cleanup failed for test order %s: %v", linkID, err)
		}
	})
	created, err := client.PostOrderCreate(models.PostOrderCreateRequest{Category: category, Symbol: symbol, Side: "Buy", OrderType: "Limit", Qty: values["BYBIT_TESTNET_QTY"], Price: values["BYBIT_TESTNET_PRICE"], TimeInForce: "PostOnly", OrderLinkId: linkID})
	if err != nil {
		t.Fatalf("place testnet order: %v", err)
	}
	if created.OrderId == "" {
		t.Fatal("placement acknowledgement has no order ID")
	}
	waitForTestnetOrder(t, client, category, symbol, created.OrderId, "New", values["BYBIT_TESTNET_PRICE"])
	_, err = client.PostOrderAmend(models.PostOrderAmendRequest{Category: category, Symbol: symbol, OrderId: created.OrderId, Price: values["BYBIT_TESTNET_AMEND_PRICE"]})
	if err != nil {
		t.Fatalf("amend testnet order: %v", err)
	}
	waitForTestnetOrder(t, client, category, symbol, created.OrderId, "New", values["BYBIT_TESTNET_AMEND_PRICE"])
	_, err = client.PostOrderCancel(models.PostOrderCancelRequest{Category: category, Symbol: symbol, OrderId: created.OrderId})
	if err != nil {
		t.Fatalf("cancel testnet order: %v", err)
	}
	waitForTestnetOrder(t, client, category, symbol, created.OrderId, "Cancelled", "")
	needsCleanup = false
}

func waitForTestnetOrder(t *testing.T, c *Client, category, symbol, id, status, price string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	lastStatus := "not visible"
	for time.Now().Before(deadline) {
		result, err := c.GetOrderRealtime(models.GetOrderRealtimeRequest{Category: category, Symbol: symbol, OrderId: id})
		if err != nil {
			t.Fatalf("query testnet order: %v", err)
		}
		for _, order := range result.List {
			if order.OrderId != id {
				continue
			}
			lastStatus = order.OrderStatus
			if order.OrderStatus == status && (price == "" || sameDecimal(order.Price, price)) {
				return
			}
			if order.OrderStatus == "Filled" || order.OrderStatus == "Rejected" || (order.OrderStatus == "Cancelled" && status != "Cancelled") {
				t.Fatalf("unexpected testnet order state %s", order.OrderStatus)
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("testnet order did not reach %s (last state: %s)", status, lastStatus)
}

func sameDecimal(a, b string) bool {
	x, ok := new(big.Rat).SetString(a)
	if !ok {
		return false
	}
	y, ok := new(big.Rat).SetString(b)
	return ok && x.Cmp(y) == 0
}
