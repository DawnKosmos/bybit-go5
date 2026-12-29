package fred

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

const testKey = "FRED_TEST_KEY_DO_NOT_USE_9f3a"

func clientWithKey(base string) *Client {
	return &Client{
		BaseURL:    base,
		KeyFromEnv: func() string { return testKey },
		HTTPClient: &http.Client{Timeout: 5 * time.Second},
	}
}

func TestFredAccessGateNoNetwork(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, KeyFromEnv: func() string { return "" }}
	ctx := context.Background()
	if _, _, err := c.SearchSeries(ctx, "CPI"); err != ErrAccessRequired {
		t.Fatalf("search without key = %v, want ErrAccessRequired", err)
	}
	if _, _, err := c.SeriesMetadata(ctx, "CPIAUCNS"); err != ErrAccessRequired {
		t.Fatalf("metadata without key = %v, want ErrAccessRequired", err)
	}
	if _, _, err := c.Observations(ctx, "CPIAUCNS", time.Time{}, time.Time{}, "", ""); err != ErrAccessRequired {
		t.Fatalf("observations without key = %v, want ErrAccessRequired", err)
	}
	if calls != 0 {
		t.Fatalf("access gate made %d network calls, want 0", calls)
	}
}

func TestFredFixturesDiscoveryAndVintages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api_key") != testKey || r.URL.Query().Get("file_type") != "json" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/series/search":
			_, _ = w.Write([]byte(`{"seriess":[
				{"id":"CPIAUCNS","title":"Consumer Price Index","units":"Index 1982-1984=100","frequency":"M","observation_start":"1913-01-01","observation_end":"2026-11-01"},
				{"id":"GDP","title":"Gross Domestic Product","units":"Billions of Dollars","frequency":"Q"}
			]}`))
		case "/series":
			_, _ = w.Write([]byte(`{"seriess":[{"id":"CPIAUCNS","title":"Consumer Price Index","units":"Index 1982-1984=100","frequency":"M"}]}`))
		case "/series/observations":
			// WHY Fixture filtert realtime_start wie FRED: das
			// Vintage-Fenster wird als Query-Parameter übergeben,
			// nicht lokal aus dem Gesamtbeleg geraten.
			if r.URL.Query().Get("realtime_start") == "2026-02-01" {
				_, _ = w.Write([]byte(`{"observations":[
					{"realtime_start":"2026-02-01","realtime_end":"9999-12-31","date":"2025-12-01","value":"324.110"},
					{"realtime_start":"2026-02-01","realtime_end":"9999-12-31","date":"2026-01-01","value":"."}
				]}`))
				return
			}
			_, _ = w.Write([]byte(`{"observations":[
				{"realtime_start":"2026-01-01","realtime_end":"2026-01-31","date":"2025-12-01","value":"324.054"},
				{"realtime_start":"2026-01-01","realtime_end":"2026-01-31","date":"2026-01-01","value":"324.189"},
				{"realtime_start":"2026-02-01","realtime_end":"9999-12-31","date":"2025-12-01","value":"324.110"},
				{"realtime_start":"2026-02-01","realtime_end":"9999-12-31","date":"2026-01-01","value":"."}
			]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := clientWithKey(srv.URL)
	ctx := context.Background()
	series, _, err := c.SearchSeries(ctx, "consumer price")
	if err != nil || len(series) != 2 || series[0].ID != "CPIAUCNS" {
		t.Fatalf("search = %v, err = %v", series, err)
	}
	if series[0].ProviderID != "fred" || series[0].CapabilityID != SearchCapabilityID || series[0].SeriesID != "ser_fred_CPIAUCNS" {
		t.Fatalf("binding missing on %+v", series[0])
	}
	meta, _, err := c.SeriesMetadata(ctx, "CPIAUCNS")
	if err != nil || meta.Units != "Index 1982-1984=100" {
		t.Fatalf("metadata = %+v, err = %v", meta, err)
	}
	obs, _, err := c.Observations(ctx, "CPIAUCNS",
		time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), "", "")
	if err != nil {
		t.Fatalf("observations err = %v", err)
	}
	// WHY [start,end) ohne realtime-Filter => 2 Vintages x 1 Datum
	// (2025-12-01), der 2026-01-01-Rand ist ausgeschlossen.
	if len(obs) != 2 {
		t.Fatalf("expected 2 vintage rows in half-open window, got %+v", obs)
	}
	if obs[0].Value != "324.054" || obs[1].Value != "324.110" || obs[0].RealtimeStart != "2026-01-01" {
		t.Fatalf("vintage ordering/values wrong: %+v", obs)
	}
	all, _, err := c.Observations(ctx, "CPIAUCNS", time.Time{}, time.Time{}, "2026-02-01", "9999-12-31")
	if err != nil || len(all) != 2 {
		t.Fatalf("vintage-window observations = %+v, err = %v", all, err)
	}
	// WHY "." ist fehlend, nicht 0 (Presence-Regel).
	if all[1].Present || all[1].Value != "." || !all[0].Present {
		t.Fatalf("presence wrong: %+v", all)
	}
}

func TestFredErrorClassificationAndRedaction(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		code   string
		retry  bool
	}{
		{401, `{"error":{"code":400,"message":"bad api_key"}}`, "PROVIDER", false},
		{403, `{"error":{"code":400,"message":"forbidden"}}`, "PROVIDER", false},
		{429, `{"error":{"code":429,"message":"limit"}}`, "RATE_LIMITED", true},
		{503, `unavailable`, "PROVIDER_DOWN", true},
		{400, `{"error":{"code":400,"message":"invalid series_id"}}`, "PROVIDER", false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(tc.status)
			// WHY Echo der Query in den Body: prüft, dass api_key auch
			// in rohen Antwortbelegen redigiert wird.
			_, _ = w.Write([]byte(tc.body + " url=" + r.URL.RawQuery))
		}))
		c := clientWithKey(srv.URL)
		_, capb, err := c.SearchSeries(context.Background(), "CPI")
		srv.Close()
		var fe *app.FetchError
		if err == nil {
			t.Fatalf("status %d: expected error", tc.status)
		}
		if !asFetchError(err, &fe) || fe.Code != tc.code || fe.Retryable != tc.retry {
			t.Fatalf("status %d: got %v", tc.status, err)
		}
		if strings.Contains(err.Error(), testKey) || strings.Contains(string(capb.Body), testKey) {
			t.Fatalf("status %d: api_key leaked in error/capture", tc.status)
		}
		if tc.status == 429 && fe.RetryAfter != 7*time.Second {
			t.Fatalf("429 RetryAfter = %v, want 7s", fe.RetryAfter)
		}
	}
}

func TestFredMalformedAndRedact(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json " + r.URL.RawQuery))
	}))
	defer srv.Close()
	_, _, err := clientWithKey(srv.URL).SearchSeries(context.Background(), "CPI")
	if err == nil || !strings.Contains(err.Error(), "decode") || strings.Contains(err.Error(), testKey) {
		t.Fatalf("malformed decode = %v", err)
	}
	plain := "https://api.stlouisfed.org/fred/series?api_key=SECRET123&file_type=json"
	got := redact(plain, "SECRET123")
	if strings.Contains(got, "SECRET123") || !strings.Contains(got, "api_key=***REDACTED***") {
		t.Fatalf("redact = %q", got)
	}
}

func TestFredRegistryDescriptors(t *testing.T) {
	a := NewAdapter()
	r := app.NewProviderRegistry()
	if err := r.Register(a); err != nil {
		t.Fatalf("register: %v", err)
	}
	rows := r.Inventory("fred", "", "")
	if len(rows) != 3 {
		t.Fatalf("inventory rows = %d, want 3", len(rows))
	}
	for _, row := range rows {
		if row.AccessStatus != "access_required" || row.PipelineEnabled || row.LiveStatus != "NOT_RUN" {
			t.Fatalf("unexpected descriptor %+v", row)
		}
	}
	r.EnvPresent = func(name string) bool { return name == KeyEnvName }
	for _, row := range r.Inventory("fred", "", "") {
		if row.AccessStatus != "ready" {
			t.Fatalf("with key: %+v", row)
		}
	}
	if a.FieldCatalog(ObservationsCapabilityID) == nil {
		t.Fatal("missing observations field catalog")
	}
	if _, err := a.Instruments(ObservationsCapabilityID); err == nil {
		t.Fatal("expected no static instruments")
	}
}

func asFetchError(err error, dst **app.FetchError) bool {
	fe, ok := err.(*app.FetchError)
	if ok {
		*dst = fe
	}
	return ok
}
