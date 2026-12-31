package transport

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// WHY a recovered handler panic must be answered with a visible JSON error
// instead of letting net/http drop the TCP connection (browsers report
// "NetworkError when attempting to fetch resource" with no cause).
func TestHandlerPanicReturnsVisibleErrorEnvelope(t *testing.T) {
	h := NewHandler(&app.Service{}, func(*http.Request) app.Actor {
		panic("simulated unexpected panic in actor resolution")
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/profile_load", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d want %d", rec.Code, http.StatusServiceUnavailable)
	}
	var errBody ErrorBody
	if err := json.NewDecoder(rec.Body).Decode(&errBody); err != nil {
		t.Fatalf("response is not JSON: %v", err)
	}
	if errBody.Code != string(domain.ErrStorageBlocked) || errBody.Message == "" {
		t.Fatalf("unexpected error body: %+v", errBody)
	}
}
