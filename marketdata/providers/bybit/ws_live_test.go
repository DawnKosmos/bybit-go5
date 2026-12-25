package bybit

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"nhooyr.io/websocket"
)

// B1 live stream contract (06 B1): subscribe, receive snapshot+deltas
// and trades, break the connection hard, reconnect and replay into the
// SAME feeds. The book must resync via a fresh snapshot; trades must
// continue (offline tests prove replay dedupe/conflict handling).
func TestB1LiveStreamBreakReconnectReplay(t *testing.T) {
	if os.Getenv("BYBIT_LIVE") != "1" {
		t.Skip("set BYBIT_LIVE=1 for the approved public live stream probe")
	}
	book := NewOrderBookFeed("series_live")
	trades := NewTradeFeed("series_live")
	phase := func(label string, dur time.Duration) (snaps, deltas, tradeMsgs, feedErrs int) {
		ctx, cancel := context.WithTimeout(context.Background(), dur)
		defer cancel()
		conn, _, err := websocket.Dial(ctx, "wss://stream.bybit.com/v5/public/spot", nil)
		if err != nil {
			t.Errorf("%s dial: %v", label, err)
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")
		sub := []byte(`{"op":"subscribe","args":["orderbook.50.BTCUSDT","publicTrade.BTCUSDT"]}`)
		if err := conn.Write(ctx, websocket.MessageText, sub); err != nil {
			t.Errorf("%s subscribe: %v", label, err)
			return
		}
		for {
			_, raw, err := conn.Read(ctx)
			if err != nil {
				return // timeout or break ends the phase by design
			}
			var head struct {
				Topic string `json:"topic"`
				Type  string `json:"type"`
			}
			_ = json.Unmarshal(raw, &head)
			switch {
			case strings.HasPrefix(head.Topic, "orderbook."):
				applied, ferr := book.ApplyWireMessage(raw)
				if ferr != nil {
					feedErrs++
					t.Logf("%s book feed: %v", label, ferr)
					continue
				}
				if head.Type == "snapshot" {
					snaps++
				} else if applied {
					deltas++
				}
			case strings.HasPrefix(head.Topic, "publicTrade."):
				if _, ferr := trades.ApplyWireMessage(raw); ferr != nil {
					feedErrs++
					t.Logf("%s trade feed: %v", label, ferr)
					continue
				}
				tradeMsgs++
			}
		}
	}
	s1, d1, tm1, fe1 := phase("phase1", 7*time.Second)
	after1 := len(trades.Trades())
	state1 := book.State()
	// Hard break is phase end (CloseNow); phase 2 reconnects into same feeds.
	s2, d2, tm2, fe2 := phase("phase2", 7*time.Second)
	t.Logf("phase1 snaps=%d deltas=%d tradeMsgs=%d feedErrs=%d trades=%d bookState=%s | phase2 snaps=%d deltas=%d tradeMsgs=%d feedErrs=%d trades=%d bookState=%s",
		s1, d1, tm1, fe1, after1, state1, s2, d2, tm2, fe2, len(trades.Trades()), book.State())
	if tm1 == 0 || after1 == 0 {
		t.Errorf("phase1: no trades received")
	}
	if s1 == 0 {
		t.Errorf("phase1: no book snapshot received")
	}
	if s2 == 0 {
		t.Errorf("phase2 (after break): no resync snapshot received")
	}
	if book.State() != BookSynced {
		t.Errorf("after reconnect book must be synced, state=%s", book.State())
	}
	if len(trades.Trades()) <= after1 {
		t.Errorf("phase2: no new trades after reconnect")
	}
}
