package bybit

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func mustTime(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

func TestB1BookSnapshotDeltaGapResyncReplay(t *testing.T) {
	feed := NewOrderBookFeed("series_1")
	snap := `{"topic":"orderbook.50.BTCUSDT","type":"snapshot","ts":1767225600000,"data":{"s":"BTCUSDT","b":[["100","1"],["99","2"]],"a":[["101","1"]],"u":100,"seq":10,"cts":1767225599999}}`
	if ok, err := feed.ApplyWireMessage([]byte(snap)); err != nil || !ok {
		t.Fatalf("snapshot: ok=%v err=%v", ok, err)
	}
	// Delta u=101: remove bid 100 (size 0), add bid 98.
	delta := `{"topic":"orderbook.50.BTCUSDT","type":"delta","ts":1767225660000,"data":{"s":"BTCUSDT","b":[["100","0"],["98","5"]],"a":[],"u":101,"seq":11,"cts":1767225659999}}`
	if ok, err := feed.ApplyWireMessage([]byte(delta)); err != nil || !ok {
		t.Fatalf("delta: ok=%v err=%v", ok, err)
	}
	book := feed.Snapshot()
	if len(book.Bids) != 2 || book.Bids[0].Price != "99" || book.Bids[1].Price != "98" || book.Bids[1].Size != "5" {
		t.Fatalf("reduced book wrong (bids desc, zero removed): %+v", book.Bids)
	}
	// Replay overlap: same delta again is an idempotent no-op.
	if ok, err := feed.ApplyWireMessage([]byte(delta)); err != nil || ok {
		t.Fatalf("replay duplicate must be no-op: ok=%v err=%v", ok, err)
	}
	// Gap u=103: sequence break invalidates the book until resync (E7).
	gap := `{"topic":"orderbook.50.BTCUSDT","type":"delta","ts":1767225720000,"data":{"s":"BTCUSDT","b":[["97","1"]],"a":[],"u":103,"seq":13,"cts":1767225719999}}`
	if _, err := feed.ApplyWireMessage([]byte(gap)); !errors.Is(err, ErrBookSequenceGap) {
		t.Fatalf("gap must be ErrBookSequenceGap, err=%v", err)
	}
	if feed.State() != BookResyncRequired {
		t.Fatalf("state after gap = %s", feed.State())
	}
	if _, err := feed.ApplyWireMessage([]byte(delta)); !errors.Is(err, ErrBookResyncRequired) {
		t.Fatalf("delta while resync-required must refuse, err=%v", err)
	}
	// Replay after break: only a fresh snapshot resyncs (06 B1).
	resnap := `{"topic":"orderbook.50.BTCUSDT","type":"snapshot","ts":1767226000000,"data":{"s":"BTCUSDT","b":[["105","7"]],"a":[["106","8"]],"u":200,"seq":20,"cts":1767225999999}}`
	if ok, err := feed.ApplyWireMessage([]byte(resnap)); err != nil || !ok {
		t.Fatalf("resync snapshot: ok=%v err=%v", ok, err)
	}
	if feed.State() != BookSynced || feed.Snapshot().Bids[0].Price != "105" {
		t.Fatalf("after resync state=%s book=%+v", feed.State(), feed.Snapshot())
	}
}

func TestB1BookDeltaBeforeSnapshotRefused(t *testing.T) {
	feed := NewOrderBookFeed("series_1")
	delta := `{"topic":"orderbook.50.BTCUSDT","type":"delta","ts":1767225660000,"data":{"s":"BTCUSDT","b":[["100","1"]],"a":[],"u":101,"seq":11}}`
	if _, err := feed.ApplyWireMessage([]byte(delta)); !errors.Is(err, ErrBookResyncRequired) {
		t.Fatalf("delta before snapshot must refuse, err=%v", err)
	}
}

func trade(id string, ms int64, price string) domain.Trade {
	return domain.Trade{SeriesID: "series_1", ExecID: id, Time: mustTime(ms), Price: price, Size: "1", Side: "Buy"}
}

func TestB1TradeFeedReplayDedupeConflict(t *testing.T) {
	feed := NewTradeFeed("series_1")
	batch := []domain.Trade{trade("e2", 1767225660000, "102"), trade("e1", 1767225600000, "101")}
	added, err := feed.Replay(batch)
	if err != nil || added != 2 {
		t.Fatalf("first replay added=%d err=%v", added, err)
	}
	// Reconnect replay of the same batch adds nothing.
	added, err = feed.Replay(batch)
	if err != nil || added != 0 {
		t.Fatalf("replay overlap added=%d err=%v", added, err)
	}
	added, err = feed.Replay([]domain.Trade{trade("e3", 1767225720000, "103")})
	if err != nil || added != 1 {
		t.Fatalf("new trade added=%d err=%v", added, err)
	}
	out := feed.Trades()
	if len(out) != 3 || out[0].ExecID != "e1" || out[2].ExecID != "e3" {
		t.Fatalf("trades sorted wrong: %+v", out)
	}
	if _, err := feed.Apply(trade("e1", 1767225600000, "999")); err == nil ||
		!strings.Contains(err.Error(), "conflicting replay") {
		t.Fatalf("conflicting execId must error, err=%v", err)
	}
}

func TestB1TradeFeedWireMessage(t *testing.T) {
	feed := NewTradeFeed("series_1")
	// WHY "S" before "s" (live key order): Go folds case, so without an
	// explicit symbol field the later "s" overwrites Side (B1 live fix).
	msg := `{"topic":"publicTrade.BTCUSDT","type":"snapshot","ts":1767225660000,"data":[
	{"T":1767225660000,"S":"Buy","v":"0.5","p":"102","i":"w1","s":"BTCUSDT","BT":false},
	{"T":1767225600000,"S":"Sell","v":"1","p":"101","i":"w0","s":"BTCUSDT","BT":true}]}`
	added, err := feed.ApplyWireMessage([]byte(msg))
	if err != nil || added != 2 {
		t.Fatalf("wire trades added=%d err=%v", added, err)
	}
	out := feed.Trades()
	if out[0].ExecID != "w0" || !out[0].Block || out[1].Price != "102" {
		t.Fatalf("wire mapping wrong: %+v", out)
	}
	// Same message again after reconnect: pure replay, zero new.
	added, err = feed.ApplyWireMessage([]byte(msg))
	if err != nil || added != 0 {
		t.Fatalf("wire replay added=%d err=%v", added, err)
	}
}

// TestFeedConcurrentAccess is the -race regression cover for task 03:
// writers (apply/replay), book snapshots and trade listings run
// concurrently, as live stream + reconnect replay + readers do.
func TestFeedConcurrentAccess(t *testing.T) {
	book := NewOrderBookFeed("series_1")
	trades := NewTradeFeed("series_1")
	snap := domain.OrderBook{SeriesID: "series_1", Time: mustTime(1767225600000), UpdateID: 100, Seq: 10,
		Bids: []domain.BookLevel{{Price: "100", Size: "1"}}, Asks: []domain.BookLevel{{Price: "101", Size: "1"}}}
	if err := book.ApplySnapshot(snap); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				_ = book.Snapshot()
				_ = book.State()
				_, _ = trades.Apply(trade(fmt.Sprintf("c%d-%d", n, j), 1767225600000, "100"))
				_ = trades.Trades()
			}
		}(i)
	}
	wg.Wait()
	if len(trades.Trades()) != 400 {
		t.Fatalf("trades=%d want 400 unique concurrent applies", len(trades.Trades()))
	}
}
