package transport

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// Response ceilings (04): MCP 64 KiB, HTTP 1 MiB over the serialized
// envelope. WHY bytes not items: the envelope itself is bounded.
const (
	MaxMCPBytes  = 64 * 1024
	MaxHTTPBytes = 1 << 20
)

// HandlerOptions implements the 03 security contract for HTTP.
// AllowedHosts is exact host:port (no wildcards, no CORS); Origins must
// match entry-for-entry; CSRF token is compared in constant time.
type HandlerOptions struct {
	AllowedHosts   []string
	AllowedOrigins []string
	CSRFToken      string
}

func allowExact(list []string, value string) bool {
	for _, item := range list {
		if subtle.ConstantTimeCompare([]byte(item), []byte(value)) == 1 {
			return true
		}
	}
	return false
}

// NewSecureHandler wraps NewHandler with loopback/host/origin/CSRF
// checks, security headers and the response ceiling. WHY explicit
// allowlists: 03 forbids CORS wildcards; the actor still comes only
// from the authenticated resolver.
func NewSecureHandler(svc *app.Service, resolve ActorResolver, opts HandlerOptions) http.Handler {
	base := NewHandler(svc, resolve)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if !allowExact(opts.AllowedHosts, r.Host) {
			writeErr(w, &domain.AppError{Code: domain.ErrForbidden, Message: "host not allowed"})
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "" && !allowExact(opts.AllowedOrigins, origin) {
			writeErr(w, &domain.AppError{Code: domain.ErrForbidden, Message: "origin not allowed"})
			return
		}
		if r.Method == http.MethodPost {
			token := r.Header.Get("X-CSRF-Token")
			if opts.CSRFToken == "" || subtle.ConstantTimeCompare([]byte(opts.CSRFToken), []byte(token)) != 1 {
				writeErr(w, &domain.AppError{Code: domain.ErrForbidden, Message: "CSRF token missing"})
				return
			}
		}
		rec := &sizeRecorder{ResponseWriter: w}
		// WHY deferred Flush: NewHandler buffers its response through
		// the recorder; without closing the buffer here Go would emit
		// an empty 200 and lose every fachliche Fehler/body.
		defer rec.Flush()
		base.ServeHTTP(rec, r)
	})
}

// sizeRecorder caps the serialized envelope; a violation is reported
// as LIMIT, never a silently truncated JSON document.
type sizeRecorder struct {
	http.ResponseWriter
	buf      bytes.Buffer
	status   int
	overflow bool
}

func (s *sizeRecorder) WriteHeader(code int) {
	if !s.overflow {
		s.status = code
	}
}

func (s *sizeRecorder) Write(b []byte) (int, error) {
	if s.overflow {
		return len(b), nil
	}
	if s.buf.Len()+len(b) > MaxHTTPBytes {
		// WHY replace the whole buffered response: a truncated JSON
		// document would look like a transport corruption, not LIMIT.
		s.overflow = true
		s.buf.Reset()
		writeErr(s.ResponseWriter, &domain.AppError{
			Code: domain.ErrLimit, Message: "HTTP response exceeds 1 MiB; narrow range or pointBudget",
		})
		return len(b), nil
	}
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.buf.Write(b)
}

func (s *sizeRecorder) Flush() {
	if !s.overflow && s.buf.Len() > 0 {
		s.ResponseWriter.WriteHeader(s.status)
		_, _ = s.ResponseWriter.Write(s.buf.Bytes())
	}
}

// EnvelopeBytes serializes an envelope for transport-size verification.
func EnvelopeBytes(env app.Envelope) ([]byte, error) {
	return json.Marshal(env)
}

// CheckMCPSize enforces the 64 KiB MCP ceiling before sending.
// Returns LIMIT with a narrower suggestion; values are never altered.
func CheckMCPSize(env app.Envelope) ([]byte, *domain.AppError) {
	b, err := EnvelopeBytes(env)
	if err != nil {
		return nil, domain.InvalidInput("result", err.Error())
	}
	if len(b) > MaxMCPBytes {
		return nil, &domain.AppError{
			Code:    domain.ErrLimit,
			Message: "MCP response exceeds 64 KiB; narrow range, limit or pointBudget",
		}
	}
	return b, nil
}

// CallChecked runs an MCP call and enforces the byte ceiling.
func (b MCPBridge) CallChecked(actor app.Actor, operationID string, params map[string]any) (CallResult, *domain.AppError) {
	res := b.Call(actor, operationID, params)
	if _, aerr := CheckMCPSize(res.Envelope); aerr != nil {
		return CallResult{Envelope: res.Envelope, Error: toErrorBody(aerr)}, aerr
	}
	return res, nil
}

var _ = strings.TrimSpace
