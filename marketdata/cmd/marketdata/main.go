// Command marketdata serves the local market-data dashboard and API.
//
// WHY a thin wiring binary: app/storage/transport/adapters are already
// complete (A1-A8, B1, B2); production use only lacked an entrypoint
// binding them to loopback HTTP. Loopback-only by default: the local
// actor model has no network authentication (03), so the listener must
// never be exposed beyond this host without a real auth resolver.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/dashboard"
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

// validateLoopbackAddr accepts only numeric loopback literals with a
// valid port. WHY numeric-only: a hostname ("localhost") resolves
// through DNS/hosts and can be repointed; a wildcard or external IP
// would expose the unauthenticated local actor model beyond this host
// (task 02). The listener must fail closed at startup, not per request.
func validateLoopbackAddr(addr string) error {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid listen address %q: %w", addr, err)
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return fmt.Errorf("listen host %q is not a numeric IP address; only loopback literals are allowed", host)
	}
	if !ip.IsLoopback() {
		return fmt.Errorf("listen host %q is not a loopback address", host)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid listen port %q", portStr)
	}
	return nil
}

// resolveCSRFToken generates a fresh random token unless the operator
// pins one via MARKETDATA_CSRF. WHY random default: the former fixed
// "local-ui" default is predictable to anyone who can read the source,
// which defeats the token as a CSRF barrier (task 02). The token is
// served only inside the loopback dashboard page; never log it.
func resolveCSRFToken(getenv func(string) string) (string, error) {
	if v := strings.TrimSpace(getenv("MARKETDATA_CSRF")); v != "" {
		return v, nil
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate CSRF token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func main() {
	if err := run(); err != nil {
		log.Fatalf("marketdata: %v", err)
	}
}

func run() error {
	addr := envOr("MARKETDATA_ADDR", "127.0.0.1:8787")
	if err := validateLoopbackAddr(addr); err != nil {
		return err
	}
	dataDir := envOr("MARKETDATA_DATA_DIR", "")
	if dataDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dataDir = filepath.Join(home, ".local", "state", "bybit-go5-marketdata")
	}
	csrf, err := resolveCSRFToken(os.Getenv)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	st, err := storage.Open(dataDir)
	if err != nil {
		return fmt.Errorf("open storage: %w", err)
	}
	defer st.Close()

	// WHY recover at startup: jobs a previous process left running have
	// no owner anymore; fail/queue them visibly instead of letting them
	// claim work forever (task 04).
	if n, err := st.RecoverInterruptedJobs(); err != nil {
		return fmt.Errorf("recover interrupted jobs: %w", err)
	} else if n > 0 {
		log.Printf("marketdata: recovered %d interrupted job(s) from previous process", n)
	}

	clock := systemClock{}
	svc := app.NewService(clock)
	registry, fetchers, discoveries, regErr := registerProviders(os.Getenv("MARKETDATA_PROVIDERS"), func(name string) bool {
		return os.Getenv(name) != ""
	})
	if regErr != nil {
		return regErr
	}
	svc.Providers = registry
	svc.Jobs = st
	svc.Coverage = st
	svc.Catalog = st
	svc.Snapshot = st
	svc.Artifacts = st
	svc.ProfileStock = st
	svc.ExportPlans = st
	svc.CuratePlans = st
	svc.Recipes = st
	svc.Audit = st
	svc.DeletePlans = st
	svc.Maintenance = st
	svc.ParquetWriter = storage.WriteBarsParquet
	svc.MLWriter = storage.WriteMLParquet
	// WHY FetcherFor/DiscoverFor (Plan §4.5): der Worker löst Fetcher und
	// Discovery aus der Job-Provider-Bindung (Plan), nicht aus einem
	// fest verdrahteten Bybit-Adapter.
	// WHY kein harter Bybit-Cast: MARKETDATA_PROVIDERS darf bybit
	// ausschließen; der Registry-Modus löst Fetcher/Discovery über
	// FetcherFor/DiscoverFor, der Legacy-Fallback bleibt optional.
	var legacyFetcher app.JobFetcher
	var legacyDiscover func() ([]app.InstrumentInfo, error)
	if f, ok := fetchers["bybit"]; ok {
		legacyFetcher = f
	}
	if d, ok := discoveries["bybit"]; ok {
		legacyDiscover = d
	}
	svc.Worker = &app.Worker{
		Store: st, Fetcher: legacyFetcher, Publisher: st, Clock: clock,
		Sleep: time.Sleep, Discover: legacyDiscover,
		FetcherFor: func(providerID string) app.JobFetcher { return fetchers[providerID] },
		DiscoverFor: func(providerID string) (func() ([]app.InstrumentInfo, error), error) {
			if fn, ok := discoveries[providerID]; ok {
				return fn, nil
			}
			return nil, fmt.Errorf("no discovery source registered for provider %q", providerID)
		},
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
	// WHY explicit timeouts: ListenAndServe has none, so a slow-dripping
	// client can pin connections indefinitely (Slowloris). WriteTimeout
	// stays generous because chart/export computations run inside the
	// request; fetch jobs themselves are asynchronous.
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	return srv.ListenAndServe()
}
