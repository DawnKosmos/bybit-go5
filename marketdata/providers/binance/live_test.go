package binance

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/providers/bybit"
)

// B2 live acceptance: minimal public read-only probes per family,
// separately named (06 B2 "jeweilige genehmigte Probe"). Gated by
// BINANCE_LIVE=1; fixtures never count as live evidence.
func TestB2LiveProbes(t *testing.T) {
	if os.Getenv("BINANCE_LIVE") != "1" {
		t.Skip("set BINANCE_LIVE=1 for the approved public live probes")
	}
	a := &Adapter{BaseURL: DefaultBaseURL}
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Minute)
	evidence := func(cap Capture) string {
		sum := sha256.Sum256(cap.Body)
		return fmt.Sprintf("status=%d sha256:%x bytes=%d", cap.StatusCode, sum[:6], len(cap.Body))
	}
	a350 := func(name string, fn func() (string, Capture, error)) {
		t.Run(name, func(t *testing.T) {
			detail, capb, err := fn()
			if err != nil {
				t.Errorf("LIVE FAIL %s: %v (%s)", name, err, evidence(capb))
				return
			}
			t.Logf("LIVE PASS %s %s (%s)", name, detail, evidence(capb))
		})
	}
	a350("bars_spot_pt1m", func() (string, Capture, error) {
		bars, capb, err := a.FetchKlines(ctx, "series_live", "BTCUSDT", now.Add(-15*time.Minute), now)
		return fmt.Sprintf("bars=%d", len(bars)), capb, err
	})
	a350("trades_spot_agg", func() (string, Capture, error) {
		tr, capb, err := a.FetchAggTrades(ctx, "series_live", "BTCUSDT",
			now.Add(-10*time.Minute).UnixMilli(), now.UnixMilli(), 100)
		return fmt.Sprintf("trades=%d", len(tr)), capb, err
	})
	a350("book_spot_depth", func() (string, Capture, error) {
		book, capb, err := a.FetchDepth(ctx, "series_live", "BTCUSDT", 100)
		return fmt.Sprintf("bids=%d asks=%d u=%d", len(book.Bids), len(book.Asks), book.UpdateID), capb, err
	})
	// Source comparison, live: same window both providers, exact-close
	// agreement count is reported, never asserted (different venues).
	t.Run("source_compare_btcusdt_1h", func(t *testing.T) {
		start, end := now.Add(-time.Hour), now
		nbars, capb, err := a.FetchKlines(ctx, "series_live", "BTCUSDT", start, end)
		if err != nil {
			t.Fatalf("binance leg: %v (%s)", err, evidence(capb))
		}
		ba := &bybit.Adapter{BaseURL: "https://api.bybit.com"}
		bpage, err := ba.FetchSpotKlinePage(ctx, "series_live", "BTCUSDT", start, end)
		if err != nil {
			t.Fatalf("bybit leg: %v", err)
		}
		byOpen := map[int64]string{}
		for _, b := range bpage.Bars {
			byOpen[b.OpenTime.UnixMilli()] = b.Close
		}
		overlap, exact := 0, 0
		for _, b := range nbars {
			if bc, ok := byOpen[b.OpenTime.UnixMilli()]; ok {
				overlap++
				if bc == b.Close {
					exact++
				}
			}
		}
		t.Logf("binance bars=%d (%s) bybit bars=%d overlap=%d exactClose=%d",
			len(nbars), evidence(capb), len(bpage.Bars), overlap, exact)
		if overlap < 50 {
			t.Fatalf("expected >=50 overlapping minutes in 1h window, got %d", overlap)
		}
	})
}
