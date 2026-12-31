package bybit

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
	"time"
)

// B1 live acceptance (06 B1): one minimal public read-only probe per
// family, separately named and separately failed — no overall release
// claim while any family is open. Gated by BYBIT_LIVE=1; a fixture run
// never counts as live evidence (02 evidence classes stay separate).
func TestB1LiveProbes(t *testing.T) {
	if os.Getenv("BYBIT_LIVE") != "1" {
		t.Skip("set BYBIT_LIVE=1 for the approved public live probes")
	}
	a := &Adapter{BaseURL: "https://api.bybit.com"}
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Minute)
	start, end := now.Add(-15*time.Minute), now
	evidence := func(cap Capture) string {
		sum := sha256.Sum256(cap.Body)
		return fmt.Sprintf("status=%d sha256:%x bytes=%d", cap.StatusCode, sum[:6], len(cap.Body))
	}
	probe := func(name string, fn func() (string, Capture, error)) {
		t.Run(name, func(t *testing.T) {
			detail, capb, err := fn()
			if err != nil {
				t.Errorf("LIVE FAIL %s: %v (%s)", name, err, evidence(capb))
				return
			}
			t.Logf("LIVE PASS %s %s (%s)", name, detail, evidence(capb))
		})
	}
	bars := func(cat, sym string) func() (string, Capture, error) {
		return func() (string, Capture, error) {
			ad := &Adapter{BaseURL: a.BaseURL, Category: cat}
			page, err := ad.FetchSpotKlinePage(ctx, "series_live", sym, start, end)
			return fmt.Sprintf("bars=%d overhang=%d", len(page.Bars), page.Overhang), page.Capture, err
		}
	}
	probe("bars_spot_pt1m", bars("spot", "BTCUSDT"))
	probe("bars_linear_pt1m", bars("linear", "BTCUSDT"))
	probe("bars_inverse_pt1m", bars("inverse", "BTCUSD"))
	for _, kind := range []string{PriceMark, PriceIndex, PricePremium} {
		k := kind
		probe("pricekline_"+k+"_linear", func() (string, Capture, error) {
			page, err := a.FetchPriceKlinePage(ctx, k, "linear", "series_live", "BTCUSDT", start, end)
			return fmt.Sprintf("bars=%d", len(page.Bars)), page.Capture, err
		})
	}
	trades := func(cat string) func() (string, Capture, error) {
		return func() (string, Capture, error) {
			tr, capb, err := a.FetchRecentTrades(ctx, cat, "series_live", "BTCUSDT", 60)
			detail := fmt.Sprintf("trades=%d", len(tr))
			if len(tr) > 0 {
				detail += fmt.Sprintf(" first=%s@%s", tr[0].ExecID, tr[0].Time.Format(time.RFC3339))
			}
			return detail, capb, err
		}
	}
	probe("trades_spot_recent", trades("spot"))
	probe("trades_linear_recent", trades("linear"))
	quotes := func(cat string) func() (string, Capture, error) {
		return func() (string, Capture, error) {
			qs, capb, err := a.FetchTickers(ctx, cat, "series_live", "BTCUSDT")
			detail := fmt.Sprintf("quotes=%d", len(qs))
			if len(qs) > 0 {
				detail += fmt.Sprintf(" bid=%s ask=%s last=%s", qs[0].BidPrice, qs[0].AskPrice, qs[0].LastPrice)
			}
			return detail, capb, err
		}
	}
	probe("quotes_spot_ticker", quotes("spot"))
	probe("quotes_linear_ticker", quotes("linear"))
	book := func(cat string) func() (string, Capture, error) {
		return func() (string, Capture, error) {
			b, capb, err := a.FetchOrderbook(ctx, cat, "series_live", "BTCUSDT", 25)
			return fmt.Sprintf("bids=%d asks=%d u=%d seq=%d", len(b.Bids), len(b.Asks), b.UpdateID, b.Seq), capb, err
		}
	}
	probe("book_spot_snapshot", book("spot"))
	probe("book_linear_snapshot", book("linear"))
	probe("funding_linear_history", func() (string, Capture, error) {
		pts, capb, err := a.FetchFundingHistory(ctx, "linear", "series_live", "BTCUSDT",
			now.Add(-7*24*time.Hour).UnixMilli(), now.UnixMilli(), 200)
		return fmt.Sprintf("points=%d", len(pts)), capb, err
	})
	probe("openinterest_linear", func() (string, Capture, error) {
		pts, cursor, capb, err := a.FetchOpenInterest(ctx, "linear", "series_live", "BTCUSDT", "1h",
			now.Add(-24*time.Hour).UnixMilli(), now.UnixMilli(), 50, "")
		return fmt.Sprintf("points=%d cursor=%q", len(pts), cursor), capb, err
	})
}
