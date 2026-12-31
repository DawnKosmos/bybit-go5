package bybit

import (
	"context"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// FetchPage implements app.JobFetcher for the A4 worker.
// WHY classification here: only the provider knows which failures are
// retryable (429/limit, 5xx, timeout) vs terminal (schema/auth/input).
func (a *Adapter) FetchPage(ctx context.Context, seriesID, symbol string, start, end time.Time) (app.FetchedPage, error) {
	page, err := a.FetchSpotKlinePage(ctx, seriesID, symbol, start, end)
	fp := app.FetchedPage{Bars: page.Bars, Raw: page.Capture.Body, StatusCode: page.Capture.StatusCode}
	if err != nil {
		fe := &app.FetchError{Message: err.Error(), Code: "PROVIDER"}
		switch {
		case page.Capture.StatusCode == 429:
			fe.Retryable = true
			fe.Code = "RATE_LIMITED"
			if ra := page.Capture.Header["Retry-After"]; ra != "" {
				if d, derr := time.ParseDuration(ra + "s"); derr == nil {
					fe.RetryAfter = d
				}
			}
		case page.Capture.StatusCode >= 500:
			fe.Retryable = true
			fe.Code = "PROVIDER_DOWN"
		case ctx.Err() != nil:
			fe.Retryable = true
			fe.Code = "TIMEOUT"
		}
		return fp, fe
	}
	return fp, nil
}

var _ app.JobFetcher = (*Adapter)(nil)
var _ = domain.IntervalPT1M
