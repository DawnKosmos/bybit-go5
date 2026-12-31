package dashboard_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DawnKosmos/bybit-go5/marketdata/dashboard"
)

func TestEmbeddedHandlerBasePathAndCSP(t *testing.T) {
	h, err := dashboard.NewHandler("/ui/")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/ui/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "assets/index-") {
		t.Fatalf("index: status=%d body=%.100q", resp.StatusCode, body)
	}
	if !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatalf("CSP missing: %v", resp.Header)
	}
	if !strings.Contains(string(body), `src="./assets/`) {
		t.Fatalf("relative asset base required for arbitrary mount path: %s", body)
	}
	// WHY: auto-mount must call /api/v1 even under /ui/ (relative ./api
	// would resolve to /ui/api/v1 and fail); no inline script for CSP.
	if !strings.Contains(string(body), `data-api-base=""`) {
		t.Fatalf("root API base attribute missing: %s", body)
	}
	custom, err := dashboard.NewHandlerWithOptions("/ui/", dashboard.Options{
		APIBase: "/tenant", CSRFToken: "tok_123",
	})
	if err != nil {
		t.Fatal(err)
	}
	cr := httptest.NewRecorder()
	custom.ServeHTTP(cr, httptest.NewRequest(http.MethodGet, "/ui/", nil))
	cbody := cr.Body.String()
	if !strings.Contains(cbody, `data-api-base="/tenant"`) || !strings.Contains(cbody, `name="md-csrf" content="tok_123"`) {
		t.Fatalf("custom options missing: %s", cbody)
	}
	if strings.Contains(string(body), "<script>") {
		t.Fatal("inline script forbidden under CSP script-src 'self'")
	}
	// Deep link still serves index, never an arbitrary file.
	deep, err := http.Get(srv.URL + "/ui/analysis/chart")
	if err != nil {
		t.Fatal(err)
	}
	db, _ := io.ReadAll(deep.Body)
	deep.Body.Close()
	if deep.StatusCode != 200 || !strings.Contains(string(db), "<title>") {
		t.Fatalf("deep link: %d %.60q", deep.StatusCode, db)
	}
	// Wrong base path is refused.
	other, err := http.Get(srv.URL + "/other/")
	if err != nil {
		t.Fatal(err)
	}
	other.Body.Close()
	if other.StatusCode != 404 {
		t.Fatalf("foreign base: %d", other.StatusCode)
	}
	// POST refused (no external effects from static handler).
	post, err := http.Post(srv.URL+"/ui/", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	post.Body.Close()
	if post.StatusCode != 405 {
		t.Fatalf("POST must be 405, got %d", post.StatusCode)
	}
}
