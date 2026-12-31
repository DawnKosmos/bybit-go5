package binance

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// B2 second provider (06 B2): same consumer ports as Bybit
// (app.JobFetcher, app.ProviderPort) without any UI or service special
// case. WHY own capture copy: providers stay isolatable — disabling
// this adapter never touches Bybit internals, and vice versa.
const (
	SpotBarsCapabilityID   = "binance.spot.bars.pt1m"
	SpotTradesCapabilityID = "binance.spot.trades.recent"
	SpotBookCapabilityID   = "binance.spot.book.snapshot"
	DefaultBaseURL         = "https://api.binance.com"
	BinanceUSBaseURL       = "https://api.binance.us"
	BinanceUSProviderID    = "binance.us"
	maxCaptureBody         = 32 << 20 // 32 MiB je Antwort (02 F2)
)

// Capability-Suffixe: eine parametrisierte Adapter-Implementierung
// bedient Binance.com und Binance.US ohne Copy-Paste und ohne
// Cross-Imports zwischen Provider-Paketen (Plan §6 / 01-B2).
const (
	capabilitySuffixBars   = "spot.bars.pt1m"
	capabilitySuffixTrades = "spot.trades.recent"
	capabilitySuffixBook   = "spot.book.snapshot"
)

// Capture is the durable raw-body record of one HTTP response.
type Capture struct {
	StatusCode int               `json:"statusCode"`
	Header     map[string]string `json:"header"`
	Body       []byte            `json:"body"`
	Incomplete bool              `json:"incomplete"`
	Err        string            `json:"error,omitempty"`
}

type captureTransport struct {
	base    http.RoundTripper
	capture Capture
}

func allowlistedHeader(k string) bool {
	ck := textproto.CanonicalMIMEHeaderKey(k)
	switch ck {
	case "Content-Type", "Content-Encoding", "Date", "Retry-After":
		return true
	}
	return strings.HasPrefix(ck, "X-Ratelimit") || strings.HasPrefix(ck, "X-Rate-Limit") ||
		strings.HasPrefix(ck, "X-Mbx-Used-Weight")
}

func (c *captureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := c.base.RoundTrip(req)
	if err != nil {
		c.capture.Err = err.Error()
		return resp, err
	}
	c.capture.StatusCode = resp.StatusCode
	c.capture.Header = map[string]string{}
	for k, vs := range resp.Header {
		if allowlistedHeader(k) && len(vs) > 0 {
			v := vs[0]
			if len(v) > 512 {
				v = v[:512]
			}
			c.capture.Header[textproto.CanonicalMIMEHeaderKey(k)] = v
		}
	}
	b, rerr := io.ReadAll(io.LimitReader(resp.Body, maxCaptureBody+1))
	resp.Body.Close()
	if rerr != nil {
		c.capture.Err = rerr.Error()
		return nil, rerr
	}
	if int64(len(b)) > maxCaptureBody {
		c.capture.Incomplete = true
		b = b[:maxCaptureBody]
	}
	c.capture.Body = b
	resp.Body = io.NopCloser(bytes.NewReader(b))
	resp.ContentLength = int64(len(b))
	return resp, nil
}

func captureClient(ctx context.Context) (*http.Client, *captureTransport) {
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.DisableCompression = true
	tr := &captureTransport{base: base}
	return &http.Client{
		Transport: tr,
		Timeout:   30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, tr
}

// Adapter is the configured Binance spot adapter. BaseURL is injectable
// for httptest fixtures; production wiring uses DefaultBaseURL or
// BinanceUSBaseURL. WHY ProviderID statt eigener Adapter-Typ: Binance.US
// ist eine eigenständige Registry-Instanz mit eigener ID, eigenen
// Capability-IDs und eigenem Ziel-Endpunkt — aber identischem
// Offline-Vertrag; kein duplizierter Client, kein Provider-Cross-Import.
type Adapter struct {
	BaseURL    string
	ProviderID string
	Now        func() time.Time
}

func (a *Adapter) providerID() string {
	if strings.TrimSpace(a.ProviderID) != "" {
		return strings.TrimSpace(a.ProviderID)
	}
	return "binance"
}

func (a *Adapter) base() string {
	if a.BaseURL == "" {
		return DefaultBaseURL
	}
	return strings.TrimSuffix(a.BaseURL, "/")
}

// capabilityID bildet die stabile, providergebundene Capability-ID.
// WHY: Serienbindung im Plan enthält Provider+Capability; identische
// Börsensymbole bei binance und binance.us bleiben getrennt (§4.5).
func (a *Adapter) capabilityID(suffix string) string {
	return a.providerID() + "." + suffix
}

func (a *Adapter) barsCapabilityID() string   { return a.capabilityID(capabilitySuffixBars) }
func (a *Adapter) tradesCapabilityID() string { return a.capabilityID(capabilitySuffixTrades) }
func (a *Adapter) bookCapabilityID() string   { return a.capabilityID(capabilitySuffixBook) }

// instrumentPrefix hält Instrument-IDs stabil und providergebunden;
// "binance.us" wird zu "instr_binance_us_" (Punkt ist kein ID-Zeichen).
func (a *Adapter) instrumentPrefix() string {
	return "instr_" + strings.ReplaceAll(a.providerID(), ".", "_") + "_"
}

func (a *Adapter) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now().UTC()
}

// get performs one captured GET and classifies provider failures the
// same way the Bybit port does (429/418 rate, 5xx down, ctx timeout).
func (a *Adapter) get(ctx context.Context, path string, q url.Values) (Capture, []byte, error) {
	hc, tr := captureClient(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.base()+path+"?"+q.Encode(), nil)
	if err != nil {
		return tr.capture, nil, err
	}
	resp, err := hc.Do(req)
	if resp != nil {
		resp.Body.Close()
	}
	if err != nil {
		return tr.capture, nil, err
	}
	if tr.capture.Incomplete {
		return tr.capture, nil, fmt.Errorf("capture incomplete: body exceeds %d bytes", maxCaptureBody)
	}
	if tr.capture.StatusCode == 429 || tr.capture.StatusCode == 418 {
		fe := &app.FetchError{Message: fmt.Sprintf("%s rate limited (status %d)", a.providerID(), tr.capture.StatusCode), Code: "RATE_LIMITED", Retryable: true}
		if ra := tr.capture.Header["Retry-After"]; ra != "" {
			if d, derr := time.ParseDuration(ra + "s"); derr == nil {
				fe.RetryAfter = d
			}
		}
		return tr.capture, nil, fe
	}
	if tr.capture.StatusCode >= 500 {
		return tr.capture, nil, &app.FetchError{Message: fmt.Sprintf("%s unavailable (status %d)", a.providerID(), tr.capture.StatusCode), Code: "PROVIDER_DOWN", Retryable: true}
	}
	if tr.capture.StatusCode != 200 {
		return tr.capture, nil, &app.FetchError{Message: fmt.Sprintf("%s http %d: %s", a.providerID(), tr.capture.StatusCode, truncate(string(tr.capture.Body), 200)), Code: "PROVIDER"}
	}
	return tr.capture, tr.capture.Body, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func canon(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	return domain.CanonicalDecimal(s)
}
