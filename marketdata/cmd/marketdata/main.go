// Command marketdata serves the local market-data dashboard and API.
//
// WHY a thin wiring binary: app/storage/transport/adapters are already
// complete (A1-A8, B1, B2); production use only lacked an entrypoint
// binding them to loopback HTTP. Loopback-only by default: the local
// actor model has no network authentication (03), so the listener must
// never be exposed beyond this host without a real auth resolver.
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/dashboard"
	"github.com/DawnKosmos/bybit-go5/marketdata/providers/bybit"
	"github.com/DawnKosmos/bybit-go5/marketdata/storage"
	"github.com/DawnKosmos/bybit-go5/marketdata/transport"
)

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	if err := run(); err != nil {
		log.Fatalf("marketdata: %v", err)
	}
}

func run() error {
	addr := envOr("MARKETDATA_ADDR", "127.0.0.1:8787")
	dataDir := envOr("MARKETDATA_DATA_DIR", "")
	if dataDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dataDir = filepath.Join(home, ".local", "state", "bybit-go5-marketdata")
	}
	csrf := envOr("MARKETDATA_CSRF", "local-ui")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	st, err := storage.Open(dataDir)
	if err != nil {
		return fmt.Errorf("open storage: %w", err)
	}
	defer st.Close()

	// Seed the instruments the dashboard offers first (spot PT1M).
	// WHY ids instr_spot_<symbol>: the dashboard selection carries the
	// instruments_list instrumentId verbatim as seriesId, and the Bybit
	// adapter mints exactly that form — seeded ids must match it or the
	// coverage/fetch path would look up an unknown series.
	for _, s := range []struct{ id, sym string }{
		{"instr_spot_BTCUSDT", "BTCUSDT"},
		{"instr_spot_ETHUSDT", "ETHUSDT"},
		{"instr_spot_SOLUSDT", "SOLUSDT"},
	} {
		if err := st.RegisterInstrument(s.id, s.sym, time.Now().UTC().AddDate(0, 0, -365)); err != nil {
			log.Printf("seed instrument %s: %v (continuing)", s.id, err)
		}
	}

	clock := systemClock{}
	svc := app.NewService(clock)
	adapter := &bybit.Adapter{BaseURL: "https://api.bybit.com"}
	svc.Provider = adapter
	svc.Jobs = st
	svc.Coverage = st
	svc.Catalog = st
	svc.Snapshot = st
	svc.Artifacts = st
	svc.ExportPlans = st
	svc.CuratePlans = st
	svc.Recipes = st
	svc.Audit = st
	svc.DeletePlans = st
	svc.Maintenance = st
	svc.ParquetWriter = storage.WriteBarsParquet
	svc.MLWriter = storage.WriteMLParquet
	svc.Worker = &app.Worker{
		Store: st, Fetcher: adapter, Publisher: st, Clock: clock,
		Sleep: time.Sleep, Discover: adapter.SpotInstruments,
	}

	// Local single-user actor: every right except delete (delete_confirm
	// additionally requires the separate operator channel, 09 R3, and
	// stays unavailable without an OperatorCheck).
	rights := map[string]bool{}
	for _, r := range []string{"read", "plan", "fetch", "control", "probe", "sample", "export", "curate", "compute", "diagnose", "report"} {
		rights[r] = true
	}
	actor := app.Actor{ID: "actor_ui", Rights: rights}

	uiHandler, err := dashboard.NewHandlerWithOptions("/ui/", dashboard.Options{
		APIBase: "", CSRFToken: csrf,
	})
	if err != nil {
		return fmt.Errorf("dashboard handler: %w", err)
	}
	apiHandler := transport.NewSecureHandler(svc, func(*http.Request) app.Actor { return actor },
		transport.HandlerOptions{
			AllowedHosts:   []string{addr},
			AllowedOrigins: []string{"http://" + addr},
			CSRFToken:      csrf,
		})

	mux := http.NewServeMux()
	mux.Handle("/ui/", uiHandler)
	mux.Handle("/api/v1/", apiHandler)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/ui/", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})

	log.Printf("marketdata listening on http://%s/ui/ (data dir %s)", addr, dataDir)
	return http.ListenAndServe(addr, mux)
}
