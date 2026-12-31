package models

import (
	"encoding/json"
	"testing"
)

// Task 09 regression cover: the documented orderbook payload (pinned
// docs submodule, websocket/public/orderbook.mdx) must decode without
// losing u/seq/cts or the bid/ask rows.
func TestWsOrderbookV5DecodesDocumentedPayload(t *testing.T) {
	raw := []byte(`{
		"topic":"orderbook.50.BTCUSDT","type":"snapshot","ts":1672304484976,"cs":7961638724,
		"data":{"s":"BTCUSDT","b":[["118.22","0.071"]],"a":[["118.23","0.057"]],"u":18521288,"seq":7961638724,"cts":1672304484976}
	}`)
	var m WsOrderbookV5
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m.Data.U != 18521288 || m.Data.Seq != 7961638724 || m.Data.Cts != 1672304484976 {
		t.Fatalf("u/seq/cts lost: u=%d seq=%d cts=%d", m.Data.U, m.Data.Seq, m.Data.Cts)
	}
	if len(m.Data.Bid) != 1 || m.Data.Bid[0] != [2]string{"118.22", "0.071"} {
		t.Fatalf("bids=%v", m.Data.Bid)
	}
	if len(m.Data.Ask) != 1 || m.Data.Ask[0] != [2]string{"118.23", "0.057"} {
		t.Fatalf("asks=%v", m.Data.Ask)
	}
}
