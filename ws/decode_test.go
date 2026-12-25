package ws

import (
	"bytes"
	"encoding/json"
	"sync"
	"testing"

	"github.com/DawnKosmos/bybit-go5/models"
)

func TestMessageTopic(t *testing.T) {
	for _, tc := range []struct{ json, want string }{
		{`{"topic":"publicTrade.BTCUSDT","data":[]}`, "publicTrade.BTCUSDT"},
		{` { "data": {"topic":"nested","text":"topic"}, "topic" : "orderbook.1.BTCUSDT" } `, "orderbook.1.BTCUSDT"},
		{`{"topic":"publicTrade.BTC\u0055SDT","data":[]}`, "publicTrade.BTCUSDT"},
		{`{"\u0074opic":"publicTrade.BTCUSDT","data":[]}`, "publicTrade.BTCUSDT"},
		{`{"data":{"topic":"nested"},"op":"ping"}`, ""},
		{`{"type":"COMMAND_RESP","data":{"successTopics":["position"]}}`, ""},
		{`{"topic":123}`, ""},
		{`{"topic":null}`, ""},
	} {
		t.Run(tc.json, func(t *testing.T) {
			if got := messageTopic([]byte(tc.json)); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRoutedPayloadValidationAndOwnership(t *testing.T) {
	var sm sync.Map
	var received []*models.WsTrade
	topic := "publicTrade.BTCUSDT"
	StoreFunc(&sm, false, topic, func(value *models.WsTrade) { received = append(received, value) })
	deliver := func(data []byte) {
		if handler, ok := sm.Load(messageTopic(data)); ok {
			handler.(func([]byte))(data)
		}
	}
	deliver([]byte(`{"topic":"publicTrade.BTCUSDT","data":`))
	deliver([]byte(`{"topic":"publicTrade.BTCUSDT","data":[{"T":"not a number"}]}`))
	if len(received) != 0 {
		t.Fatal("invalid payload reached callback")
	}
	first := []byte(`{"topic":"publicTrade.BTCUSDT","data":[{"T":1,"p":"100"}]}`)
	deliver(first)
	for i := range first {
		first[i] = 'x'
	} // Callback values must not borrow the network buffer.
	deliver([]byte(`{"topic":"publicTrade.BTCUSDT","data":[{"T":2,"p":"200"}]}`))
	if len(received) != 2 || received[0] == received[1] || received[0].Data[0].Price != "100" || received[0].Data[0].Timestamp != 1 || received[1].Data[0].Timestamp != 2 {
		t.Fatal("callback object was reused or corrupted")
	}
}

// Compare routing plus the actual stored typed handler, without network/queue
// overhead. Payloads model single/batched trades and a 200-level orderbook.
func BenchmarkMessageDecode(b *testing.B) {
	trade := []byte(`{"topic":"publicTrade.BTCUSDT","type":"snapshot","ts":1700000000000,"data":[{"T":1700000000000,"s":"BTCUSDT","S":"Buy","v":"0.001","p":"65000.10","L":"PlusTick","i":"trade-1","BT":false}]}`)
	var batch bytes.Buffer
	batch.WriteString(`{"topic":"publicTrade.BTCUSDT","type":"snapshot","ts":1700000000000,"data":[`)
	item := []byte(`{"T":1700000000000,"s":"BTCUSDT","S":"Buy","v":"0.001","p":"65000.10","L":"PlusTick","i":"trade-1","BT":false}`)
	for i := 0; i < 100; i++ {
		if i > 0 {
			batch.WriteByte(',')
		}
		batch.Write(item)
	}
	batch.WriteString(`]}`)
	var book bytes.Buffer
	book.WriteString(`{"topic":"orderbook.200.BTCUSDT","type":"snapshot","ts":1700000000000,"data":{"s":"BTCUSDT","b":[`)
	for i := 0; i < 200; i++ {
		if i > 0 {
			book.WriteByte(',')
		}
		book.WriteString(`["64999.10","0.01"]`)
	}
	book.WriteString(`],"a":[`)
	for i := 0; i < 200; i++ {
		if i > 0 {
			book.WriteByte(',')
		}
		book.WriteString(`["65000.10","0.02"]`)
	}
	book.WriteString(`]}}`)
	for _, payload := range []struct {
		name string
		data []byte
		book bool
	}{{"trade", trade, false}, {"100_trades", batch.Bytes(), false}, {"orderbook_200", book.Bytes(), true}} {
		for _, fast := range []bool{false, true} {
			path := "previous"
			if fast {
				path = "topic_lookup"
			}
			b.Run(payload.name+"/"+path, func(b *testing.B) {
				var sm sync.Map
				topic := messageTopic(payload.data)
				if payload.book {
					StoreFunc(&sm, false, topic, func(v *models.WsOrderbook) {
						if v.Data.Symbol != "BTCUSDT" {
							b.Fatal("bad decode")
						}
					})
				} else {
					StoreFunc(&sm, false, topic, func(v *models.WsTrade) {
						if len(v.Data) == 0 {
							b.Fatal("bad decode")
						}
					})
				}
				b.ReportAllocs()
				b.SetBytes(int64(len(payload.data)))
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					key := ""
					if fast {
						key = messageTopic(payload.data)
					} else {
						var envelope struct {
							Op      string `json:"op"`
							Success bool   `json:"success"`
							ReqId   string `json:"req_id"`
							Topic   string `json:"topic"`
							RetMsg  string `json:"ret_msg"`
							Type    string `json:"type"`
						}
						if err := json.Unmarshal(payload.data, &envelope); err != nil {
							b.Fatal(err)
						}
						key = envelope.Topic
					}
					handler, ok := sm.Load(key)
					if !ok {
						b.Fatal("missing handler")
					}
					handler.(func([]byte))(payload.data)
				}
			})
		}
	}
}
