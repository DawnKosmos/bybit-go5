package bybit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/DawnKosmos/bybit-go5/models"
)

func pointer[T any](v T) *T { return &v }

func orderClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := New(server.Client(), server.URL, &Account{PublicKey: "test-key", SecretKey: "test-secret"}, true)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// Verify signatures against the actual bytes received, not a re-encoded payload.
func signedBody(t *testing.T, r *http.Request) []byte {
	t.Helper()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Error(err)
		return nil
	}
	payload := string(body)
	if r.Method == http.MethodGet {
		payload = r.URL.RawQuery
	}
	timestamp := r.Header.Get("X-BAPI-TIMESTAMP")
	if timestamp == "" || r.Header.Get("X-BAPI-API-KEY") != "test-key" || r.Header.Get("X-BAPI-RECV-WINDOW") != "5000" {
		t.Error("missing authentication headers")
	}
	mac := hmac.New(sha256.New, []byte("test-secret"))
	mac.Write([]byte(timestamp + "test-key" + "5000" + payload))
	if r.Header.Get("X-BAPI-SIGN") != hex.EncodeToString(mac.Sum(nil)) {
		t.Error("incorrect signature")
	}
	return body
}

func TestOrderLifecycle(t *testing.T) {
	var step int32
	client := orderClient(t, func(w http.ResponseWriter, r *http.Request) {
		index := atomic.AddInt32(&step, 1) - 1
		body := signedBody(t, r)
		if r.Method == http.MethodPost && r.Header.Get("Content-Type") != "application/json" {
			t.Error("expected JSON body")
		}
		var fields map[string]any
		if len(body) > 0 {
			if err := json.Unmarshal(body, &fields); err != nil {
				t.Error(err)
			}
		}
		switch index {
		case 0:
			if r.Method != "POST" || r.URL.Path != "/v5/order/create" {
				t.Error("incorrect create route")
			}
			if fields["symbol"] != "BTCUSDT" || fields["qty"] != "0.001" || fields["reduceOnly"] != false || fields["positionIdx"] != float64(0) {
				t.Errorf("incorrect create body: %s", body)
			}
			if _, ok := fields["mmp"]; ok {
				t.Error("absent optional field was sent")
			}
		case 1:
			if r.Method != "GET" || r.URL.Path != "/v5/order/realtime" {
				t.Error("incorrect query route")
			}
			q := r.URL.Query()
			if q.Get("orderLinkId") != "client order/+" || q.Get("category") != "linear" {
				t.Error("incorrect query encoding")
			}
			if q.Has("limit") {
				t.Error("optional empty query field was sent")
			}
			io.WriteString(w, `{"retCode":0,"retMsg":"OK","result":{"category":"linear","list":[{"orderId":"order-1","orderStatus":"New","cumFeeDetail":{"USDT":"0.01"}}],"nextPageCursor":"next"}}`)
			return
		case 2:
			if r.URL.Path != "/v5/order/amend" || fields["price"] != "21000" || fields["orderId"] != "order-1" {
				t.Error("incorrect amendment")
			}
		case 3:
			if r.URL.Path != "/v5/order/cancel" || fields["orderId"] != "order-1" {
				t.Error("incorrect cancellation")
			}
		default:
			t.Error("unexpected extra request")
		}
		io.WriteString(w, `{"retCode":0,"retMsg":"OK","result":{"orderId":"order-1","orderLinkId":"client order/+"}}`)
	})
	created, err := client.PostOrderCreate(models.PostOrderCreateRequest{Category: "linear", Symbol: "BTCUSDT", Side: "Buy", OrderType: "Limit", Qty: "0.001", Price: "20000", OrderLinkId: "client order/+", ReduceOnly: pointer(false), PositionIdx: pointer(int64(0))})
	if err != nil {
		t.Fatal(err)
	}
	if created.OrderId != "order-1" {
		t.Fatal("missing order ID")
	}
	orders, err := client.GetOrderRealtime(models.GetOrderRealtimeRequest{Category: "linear", Symbol: "BTCUSDT", OrderLinkId: "client order/+"})
	if err != nil {
		t.Fatal(err)
	}
	if len(orders.List) != 1 || orders.List[0].OrderStatus != "New" || orders.NextPageCursor != "next" || !strings.Contains(string(orders.List[0].CumFeeDetail), "USDT") {
		t.Fatal("order query lost fields")
	}
	amended, err := client.PostOrderAmend(models.PostOrderAmendRequest{Category: "linear", Symbol: "BTCUSDT", OrderId: created.OrderId, Price: "21000"})
	if err != nil {
		t.Fatal(err)
	}
	if amended.OrderId != created.OrderId {
		t.Fatal("amendment lost ID")
	}
	canceled, err := client.PostOrderCancel(models.PostOrderCancelRequest{Category: "linear", Symbol: "BTCUSDT", OrderId: created.OrderId})
	if err != nil {
		t.Fatal(err)
	}
	if canceled.OrderId != created.OrderId {
		t.Fatal("cancellation lost ID")
	}
	if atomic.LoadInt32(&step) != 4 {
		t.Fatalf("got %d requests", step)
	}
}

func TestBatchOrders(t *testing.T) {
	for _, operation := range []string{"create", "amend", "cancel"} {
		t.Run(operation, func(t *testing.T) {
			client := orderClient(t, func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Category string
					Request  []map[string]any
				}
				if err := json.Unmarshal(signedBody(t, r), &body); err != nil {
					t.Error(err)
				}
				if r.URL.Path != "/v5/order/"+operation+"-batch" || len(body.Request) != 2 || body.Request[0]["symbol"] != "BTCUSDT" {
					t.Error("invalid batch route or array")
				}
				io.WriteString(w, `{"retCode":0,"retMsg":"OK","result":{"list":[{"orderId":"order-1","symbol":"BTCUSDT"},{"orderId":"","symbol":"ETHUSDT"}]},"retExtInfo":{"list":[{"code":0,"msg":"OK"},{"code":110007,"msg":"Insufficient balance"}]},"time":123}`)
			})
			var code int
			var id string
			var err error
			switch operation {
			case "create":
				r, e := client.PostOrderCreateBatch(models.PostOrderCreateBatchRequest{Category: "linear", Request: []models.PostOrderCreateBatchRequestItem{{Symbol: "BTCUSDT", Side: "Buy", OrderType: "Limit", Qty: "0.001", Price: "20000"}, {Symbol: "ETHUSDT", Side: "Buy", OrderType: "Limit", Qty: "0.01", Price: "1000"}}})
				err = e
				if r != nil {
					id = r.Result.List[0].OrderId
					code = r.RetExtInfo.List[1].Code
				}
			case "amend":
				r, e := client.PostOrderAmendBatch(models.PostOrderAmendBatchRequest{Category: "linear", Request: []models.PostOrderAmendBatchRequestItem{{Symbol: "BTCUSDT", OrderId: "order-1", Price: "21000"}, {Symbol: "ETHUSDT", OrderId: "order-2", Price: "1100"}}})
				err = e
				if r != nil {
					id = r.Result.List[0].OrderId
					code = r.RetExtInfo.List[1].Code
				}
			case "cancel":
				r, e := client.PostOrderCancelBatch(models.PostOrderCancelBatchRequest{Category: "linear", Request: []models.PostOrderCancelBatchRequestItem{{Symbol: "BTCUSDT", OrderId: "order-1"}, {Symbol: "ETHUSDT", OrderId: "order-2"}}})
				err = e
				if r != nil {
					id = r.Result.List[0].OrderId
					code = r.RetExtInfo.List[1].Code
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			if id != "order-1" || code != 110007 {
				t.Fatal("lost batch results or per-order errors")
			}
		})
	}
}

func TestCancelAll(t *testing.T) {
	client := orderClient(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.Unmarshal(signedBody(t, r), &body)
		if r.URL.Path != "/v5/order/cancel-all" || body["symbol"] != "BTCUSDT" {
			t.Error("incorrect cancel-all request")
		}
		io.WriteString(w, `{"retCode":0,"retMsg":"OK","result":{"list":[{"orderId":"order-1","orderLinkId":"link-1"}],"success":"1"}}`)
	})
	r, err := client.PostOrderCancelAll(models.PostOrderCancelAllRequest{Category: "linear", Symbol: "BTCUSDT"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Success != "1" || len(r.List) != 1 {
		t.Fatal("lost cancellation results")
	}
}

func TestOrderFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		code   int
		want   string
	}{
		{"rejected", 200, `{"retCode":110007,"retMsg":"Insufficient balance","result":{}}`, 110007, ""},
		{"rejected with unexpected result", 200, `{"retCode":110007,"retMsg":"Insufficient balance","result":[]}`, 110007, ""},
		{"rate limit", 429, `Too many requests`, 0, "HTTP status 429"},
		{"server error", 503, `unavailable`, 0, "HTTP status 503"},
		{"malformed JSON", 200, `{`, 0, "decode bybit response"},
		{"wrong field type", 200, `{"retCode":0,"result":{"orderId":123}}`, 0, "decode bybit response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls int32
			client := orderClient(t, func(w http.ResponseWriter, r *http.Request) {
				atomic.AddInt32(&calls, 1)
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			})
			result, err := client.PostOrderCreate(models.PostOrderCreateRequest{Category: "linear", Symbol: "BTCUSDT", Side: "Buy", OrderType: "Limit", Qty: "0.001"})
			if err == nil || result != nil {
				t.Fatal("expected an error and no order result")
			}
			if tc.code != 0 {
				var apiErr *APIError
				if !errors.As(err, &apiErr) || apiErr.Code != tc.code {
					t.Fatalf("lost API code: %v", err)
				}
			} else if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("unexpected error: %v", err)
			}
			if atomic.LoadInt32(&calls) != 1 {
				t.Fatal("mutation was retried")
			}
		})
	}
}

func TestGETWithPlainOutput(t *testing.T) {
	client := orderClient(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"value":"OK"}`) })
	var result map[string]string
	if err := client.GET("/plain", nil, &result); err != nil {
		t.Fatal(err)
	}
	if result["value"] != "OK" {
		t.Fatal("lost plain JSON output")
	}
}
