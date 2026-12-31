package ws

// WHY no live dial and no infinite loop: the former TestPing connected
// to the real Bybit stream and spun forever. Standard tests must be
// offline and terminating (task 01). Live stream probes belong behind
// an explicit opt-in, like the marketdata BYBIT_LIVE tests.

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// TestSubscriptionsConcurrentAccess hammers the subscription registry
// the way Read (manageSubscription), GetSubscriptions and resubscribe
// do concurrently after a reconnect. Under -race this proves the map
// accesses are synchronized (task 03 regression cover).
func TestSubscriptionsConcurrentAccess(t *testing.T) {
	s := &Stream{subscriptions: map[string]struct{}{}}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				id := fmt.Sprintf("topic.%d.%d", n, j%10)
				s.manageSubscription("subscribe", id)
				_ = s.GetSubscriptions()
				s.manageSubscription("unsubscribe", id)
			}
		}(i)
	}
	wg.Wait()
	s.manageSubscription("subscribe", "orderbook.50.BTCUSDT")
	got := s.GetSubscriptions()
	found := false
	for _, v := range got {
		if v == "orderbook.50.BTCUSDT" {
			found = true
		}
	}
	if !found {
		t.Fatalf("subscriptions=%v missing orderbook.50.BTCUSDT", got)
	}
	if strings.Join(got, ",") == "" {
		t.Fatal("expected at least the seeded subscription")
	}
}

func TestSendNotConnected(t *testing.T) {
	s := &Stream{subscriptions: map[string]struct{}{}}
	if err := s.Send(map[string]any{"op": "ping"}); err == nil {
		t.Fatal("Send on a never-connected stream must error, not panic or write")
	}
}
