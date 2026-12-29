package fred

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// ErrAccessRequired wird vor jedem Netzaufruf geliefert, wenn FRED_API_KEY
// fehlt (Provider-Plan §4.1: kein Netz ohne Konfiguration).
var ErrAccessRequired = errors.New("fred: env FRED_API_KEY fehlt")

// Capture ist der rohe Antwortbeleg; Body ist bereits redigiert, damit
// kein API-Key in Fehlermeldungen, Audits oder Captures landet.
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
	key     string
}

func allowlistedHeader(k string) bool {
	ck := textproto.CanonicalMIMEHeaderKey(k)
	switch ck {
	case "Content-Type", "Date", "Retry-After":
		return true
	}
	return strings.HasPrefix(ck, "X-Ratelimit")
}

func (c *captureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := c.base.RoundTrip(req)
	if err != nil {
		c.capture.Err = redact(err.Error(), c.key)
		return resp, err
	}
	c.capture.StatusCode = resp.StatusCode
	c.capture.Header = map[string]string{}
	for k, vs := range resp.Header {
		if allowlistedHeader(k) && len(vs) > 0 {
			v := redact(vs[0], c.key)
			if len(v) > 512 {
				v = v[:512]
			}
			c.capture.Header[textproto.CanonicalMIMEHeaderKey(k)] = v
		}
	}
	b, rerr := io.ReadAll(io.LimitReader(resp.Body, maxCaptureBody+1))
	resp.Body.Close()
	if rerr != nil {
		c.capture.Err = redact(rerr.Error(), c.key)
		return nil, rerr
	}
	// WHY harte Capture-Grenze: ein zu großer Antwortkörper wird als
	// unvollständig markiert und nie still als vollständiges Ergebnis
	// geparst (02 F2, §4.2 Capture-Grenze).
	if int64(len(b)) > maxCaptureBody {
		c.capture.Incomplete = true
		b = b[:maxCaptureBody]
	}
	c.capture.Body = redactBody(b, c.key)
	resp.Body = io.NopCloser(bytes.NewReader(c.capture.Body))
	resp.ContentLength = int64(len(c.capture.Body))
	return resp, nil
}

// Client ist der konfigurierte FRED-HTTP-Client. KeyFromEnv ist
// injizierbar, damit Offline-Tests die Anwesenheit prüfen ohne echte
// Secrets zu lesen. WHY eigener Typ neben dem Registry-Adapter:
// Request-/Capture-Verantwortung bleibt von der Inventar-Schicht getrennt.
type Client struct {
	BaseURL    string
	KeyFromEnv func() string
	HTTPClient *http.Client
}

func (a *Client) base() string {
	if a.BaseURL == "" {
		return DefaultBaseURL
	}
	return strings.TrimSuffix(a.BaseURL, "/")
}

func (a *Client) key() string {
	if a.KeyFromEnv != nil {
		return a.KeyFromEnv()
	}
	return os.Getenv(KeyEnvName)
}

// get führt genau eine redigierte GET-Anfrage aus. WHY Gate vor Client:
// ohne Key darf keine Anfrage das Haus verlassen, auch nicht in Tests
// mit gesetztem BaseURL (Plan §4.1/§6).
func (a *Client) get(ctx context.Context, path string, q url.Values) (Capture, []byte, error) {
	key := a.key()
	if strings.TrimSpace(key) == "" {
		return Capture{}, nil, ErrAccessRequired
	}
	q.Set("api_key", key)
	if q.Get("file_type") == "" {
		q.Set("file_type", "json")
	}
	hc := a.HTTPClient
	if hc == nil {
		// WHY kein Redirect: eine Weiterleitung könnte den Key an eine
		// fremde Domain übertragen; 30x bleibt sichtbarer Fehler.
		hc = &http.Client{
			Timeout: 30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	baseTransport := hc.Transport
	if baseTransport == nil {
		baseTransport = http.DefaultTransport.(*http.Transport).Clone()
	}
	tr := &captureTransport{base: baseTransport, key: key}
	hc = cloneHTTPClient(hc, tr)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.base()+path+"?"+q.Encode(), nil)
	if err != nil {
		return tr.capture, nil, errors.New(redact(err.Error(), key))
	}
	resp, err := hc.Do(req)
	if resp != nil {
		resp.Body.Close()
	}
	if err != nil {
		return tr.capture, nil, errors.New(redact(err.Error(), key))
	}
	if tr.capture.Incomplete {
		return tr.capture, nil, fmt.Errorf("fred: capture incomplete (body exceeds %d bytes)", maxCaptureBody)
	}
	if statusAccessBlocked(tr.capture.StatusCode) {
		return tr.capture, nil, &app.FetchError{
			Message: fmt.Sprintf("fred access blocked (status %d): %s", tr.capture.StatusCode, bodyExcerpt(tr.capture.Body)),
			Code:    "PROVIDER",
		}
	}
	if tr.capture.StatusCode == http.StatusTooManyRequests {
		fe := &app.FetchError{
			Message: fmt.Sprintf("fred rate limited (status 429): %s", bodyExcerpt(tr.capture.Body)),
			Code:    "RATE_LIMITED", Retryable: true,
		}
		// WHY Retry-After respektieren, wenn FRED es sendet; sonst
		// bleibt RetryAfter 0 und der Worker nutzt sein Standard-Budget.
		if ra := tr.capture.Header["Retry-After"]; ra != "" {
			if d, derr := time.ParseDuration(ra + "s"); derr == nil {
				fe.RetryAfter = d
			}
		}
		return tr.capture, nil, fe
	}
	if tr.capture.StatusCode >= 500 {
		return tr.capture, nil, &app.FetchError{
			Message: fmt.Sprintf("fred unavailable (status %d): %s", tr.capture.StatusCode, bodyExcerpt(tr.capture.Body)),
			Code:    "PROVIDER_DOWN", Retryable: true,
		}
	}
	if tr.capture.StatusCode != http.StatusOK {
		return tr.capture, nil, &app.FetchError{
			Message: fmt.Sprintf("fred http %d: %s", tr.capture.StatusCode, bodyExcerpt(tr.capture.Body)),
			Code:    "PROVIDER",
		}
	}
	return tr.capture, tr.capture.Body, nil
}

func statusAccessBlocked(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden
}

func bodyExcerpt(b []byte) string {
	s := string(b)
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

func cloneHTTPClient(base *http.Client, tr http.RoundTripper) *http.Client {
	cp := *base
	cp.Transport = tr
	return &cp
}
