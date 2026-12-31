package bybit

// WHY no api_key_live.txt and no live order: the former test read a real
// key file and placed a real order. Standard tests must need neither
// credentials nor network and execute no orders (task 01). Signing is
// proven against a local mock that requires the auth headers.

import (
	"testing"

	"github.com/DawnKosmos/bybit-go5/models"
)

func TestAuthentificationMockPostOrderCreate(t *testing.T) {
	c := mockClient(t, mockBybitServer(t))
	resp, err := c.PostOrderCreate(models.PostOrderCreateRequest{
		Category:  "linear",
		Symbol:    "BTCUSDT",
		Side:      "Buy",
		OrderType: "Limit",
		Qty:       "0.001",
		Price:     "22000.12",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.OrderId != "mock-order-1" {
		t.Fatalf("orderId=%q want mock-order-1", resp.OrderId)
	}
}
