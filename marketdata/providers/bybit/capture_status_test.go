package bybit

// Live-Befund 2026-12-30: CloudFront-Geo-Block (403, Nicht-JSON-Body)
// wurde als "decode error: invalid character 'e'..." gemeldet und
// verdeckte die Ursache. Vertrag: HTTP-Status + Body-Auszug statt
// Decode-Fehler (statusFailure in capture.go).
import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSpotInstruments403SurfacesStatusAndBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("{ error:The Amazon CloudFront distribution is configured to block access from your country }"))
	}))
	defer srv.Close()

	a := &Adapter{BaseURL: srv.URL, RetrySleep: func(time.Duration) {}}
	_, err := a.SpotInstruments()
	if err == nil {
		t.Fatal("want error on 403")
	}
	msg := err.Error()
	if !strings.Contains(msg, "spot instruments failed (status 403)") {
		t.Fatalf("status prefix missing: %q", msg)
	}
	if !strings.Contains(msg, "CloudFront") {
		t.Fatalf("body excerpt missing: %q", msg)
	}
	if strings.Contains(msg, "decode error") {
		t.Fatalf("decode error must not mask the HTTP failure: %q", msg)
	}
}
