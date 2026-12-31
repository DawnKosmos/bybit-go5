package bybit

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/textproto"
	"strings"
	"time"
)

// WHY: Die Capture-Grenze liegt vor jeder typisierten Dekodierung
// (01-architektur.md:26, 02-daten.md F2). Hash gilt ueber exakt empfangene
// HTTP-Entity-Bytes nach Transfer-Framing, vor jeder Dekompression.
const MaxCaptureBody = 32 << 20 // 32 MiB Eingangsgrenze je Antwort (02 F2)

// Capture is the durable raw-body record of one HTTP response.
type Capture struct {
	StatusCode int               `json:"statusCode"`
	Header     map[string]string `json:"header"`
	Body       []byte            `json:"body"`
	Incomplete bool              `json:"incomplete"` // body exceeded limit; prefix only
	Err        string            `json:"error,omitempty"`
}

// allowlistedHeader reports whether a response header may be persisted.
// WHY allowlist: no cookies/auth/location/secrets in objects or logs (02).
func allowlistedHeader(k string) bool {
	ck := textproto.CanonicalMIMEHeaderKey(k)
	switch ck {
	case "Content-Type", "Content-Encoding", "Date", "Retry-After":
		return true
	}
	return strings.HasPrefix(ck, "X-Ratelimit") || strings.HasPrefix(ck, "X-Rate-Limit")
}

// CaptureTransport secures status, allowlisted headers and exact body
// bytes before the root client decodes them, then replays the body.
type CaptureTransport struct {
	Base    http.RoundTripper
	Capture Capture
	Limit   int64
	Ctx     context.Context
}

func (c *CaptureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if c.Ctx != nil {
		if err := c.Ctx.Err(); err != nil {
			c.Capture.Err = err.Error()
			return nil, err
		}
		req = req.WithContext(c.Ctx)
	}
	limit := c.Limit
	if limit <= 0 {
		limit = MaxCaptureBody
	}
	resp, err := c.Base.RoundTrip(req)
	if err != nil {
		c.Capture.Err = err.Error()
		return resp, err
	}
	c.Capture.StatusCode = resp.StatusCode
	c.Capture.Header = map[string]string{}
	for k, vs := range resp.Header {
		if allowlistedHeader(k) && len(vs) > 0 {
			v := vs[0]
			if len(v) > 512 {
				v = v[:512]
			}
			c.Capture.Header[textproto.CanonicalMIMEHeaderKey(k)] = v
		}
	}
	b, rerr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	resp.Body.Close()
	if rerr != nil {
		c.Capture.Err = rerr.Error()
		return nil, rerr
	}
	if int64(len(b)) > limit {
		c.Capture.Incomplete = true
		b = b[:limit]
	}
	c.Capture.Body = b
	resp.Body = io.NopCloser(bytes.NewReader(b))
	resp.ContentLength = int64(len(b))
	return resp, nil
}

// statusFailure formatiert einen HTTP-Fehler aus der Capture heraus.
// WHY (Live-Befund 2026-12-30): Ein CloudFront-Geo-Block liefert 403 mit
// Nicht-JSON-Body; der generierte Client meldet dann nur
// "decode error: invalid character 'e'..." und die eigentliche Ursache
// (Status + Grund) geht verloren. Bei status>=400 trägt die Meldung
// daher Status und einen gekürzten Body-Auszug statt des Decode-Fehlers
// (die exakten Bytes bleiben in der Capture gesichert, 02 F2).
func statusFailure(op string, cap Capture, err error) error {
	if cap.StatusCode >= 400 {
		body := strings.Join(strings.Fields(string(cap.Body)), " ")
		if len(body) > 180 {
			body = body[:180]
		}
		if body != "" {
			return fmt.Errorf("%s failed (status %d): %s", op, cap.StatusCode, body)
		}
		return fmt.Errorf("%s failed (status %d): %w", op, cap.StatusCode, err)
	}
	return fmt.Errorf("%s failed (status %d): %w", op, cap.StatusCode, err)
}

// NewCaptureClient builds the per-call client: compression disabled so the
// hash covers the exact wire entity, redirects never followed (02 F2:
// auch nicht gleicher Host), 30s je Request (03 Startprofil).
func NewCaptureClient(ctx context.Context, tr *CaptureTransport) *http.Client {
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.DisableCompression = true
	tr.Base = base
	tr.Ctx = ctx
	return &http.Client{
		Transport: tr,
		Timeout:   30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
