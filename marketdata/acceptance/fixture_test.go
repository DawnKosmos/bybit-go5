package acceptance_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/dashboard"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/storage"
	"github.com/DawnKosmos/bybit-go5/marketdata/transport"
)

// E8c measurement fixture (05): really 1,000,000 bars and 10,000
// catalogue entries — never a scaled-down substitute. Shared by the
// server-time test and the visible browser test so both measure the
// identical local dataset.
const (
	benchBars    = 1_000_000
	benchCatalog = 10_000
	benchWarmup  = 30
	benchChunk   = 10_000
	benchSnap    = "snap_1m"
	benchSeries  = "series_1"
)

// fixtureProvider serves the local instrument inventory without any live
// provider access (05: 100 instrument options, zero provider requests).
type fixtureProvider struct{}

func (fixtureProvider) SpotInstruments() ([]app.InstrumentInfo, error) {
	items := make([]app.InstrumentInfo, 0, 100)
	items = append(items, app.InstrumentInfo{
		InstrumentID: benchSeries, Symbol: "BTCUSDT", Status: "bedient", Version: 1,
	})
	for i := 1; i < 100; i++ {
		items = append(items, app.InstrumentInfo{
			InstrumentID: fmt.Sprintf("series_%d", i),
			Symbol:       fmt.Sprintf("SYM%dUSDT", i),
			Status:       "bedient", Version: 1,
		})
	}
	return items, nil
}

func (fixtureProvider) FieldCatalog() []app.FieldInfo { return nil }

func startMillionBarFixture(t *testing.T) (*httptest.Server, *fakeFetcher) {
	t.Helper()
	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.RegisterInstrument(benchSeries, "BTCUSDT", t0); err != nil {
		t.Fatal(err)
	}
	// WHY 100 instrument options (05): browser selection must exercise a
	// realistically sized local instrument list, not a single-option stub.
	for i := 1; i < 100; i++ {
		if err := st.RegisterInstrument(fmt.Sprintf("series_%d", i), fmt.Sprintf("SYM%dUSDT", i), t0); err != nil {
			t.Fatal(err)
		}
	}
	// WHY 10k bars per partition (02/05): a 200-point chart selects one or
	// two partitions instead of decoding 100k rows; total remains 1,000,000.
	start := t0
	for off := 0; off < benchBars; off += benchChunk {
		bars := make([]domain.Bar, 0, benchChunk)
		for i := off; i < off+benchChunk; i++ {
			at := start.Add(time.Duration(i) * time.Minute)
			bars = append(bars, domain.Bar{
				SeriesID: benchSeries, OpenTime: at, EndExclusive: at.Add(time.Minute),
				Open: "100", High: "101", Low: "99", Close: "100.5", Volume: "1", Turnover: "100.5",
				Presence: map[string]domain.Presence{
					"open": domain.Present, "high": domain.Present, "low": domain.Present,
					"close": domain.Present, "volume": domain.Present, "turnover": domain.Present,
				},
				Final: true, InstrumentVersion: 1, RawRef: "raw", RowPos: at.UnixMilli(),
			})
		}
		var buf bytes.Buffer
		if err := storage.WriteBarsParquet(&buf, bars); err != nil {
			t.Fatal(err)
		}
		h, err := st.PutBytes(buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		if err := st.RegisterBarsObject(benchSeries, h, bars[0].OpenTime, bars[len(bars)-1].EndExclusive); err != nil {
			t.Fatal(err)
		}
		if _, err := st.DB.Exec(`INSERT INTO manifests(manifest_id,snapshot_id,checkpoint,created_at) VALUES(?,?,?,?)`,
			fmt.Sprintf("mf_%d", off/benchChunk), benchSnap, "cur", "2026-01-01T00:00:00Z"); err != nil {
			t.Fatal(err)
		}
		if _, err := st.DB.Exec(`INSERT INTO manifest_entries(manifest_id,hash,position) VALUES(?,?,0)`,
			fmt.Sprintf("mf_%d", off/benchChunk), h); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < benchCatalog; i++ {
		h := fmt.Sprintf("%064x", i+1)
		if _, err := st.DB.Exec(`INSERT OR IGNORE INTO objects(hash,nbytes,created_at) VALUES(?,?,?)`,
			h, 1024, "2026-01-01T00:00:00Z"); err != nil {
			t.Fatal(err)
		}
	}
	clock := app.FixtureClock{T: t0.Add(2 * time.Hour)}
	svc := app.NewService(clock)
	fake := &fakeFetcher{}
	svc.Provider = &fixtureProvider{}
	svc.Jobs = st
	svc.Coverage = st
	svc.Catalog = st
	svc.Snapshot = st
	svc.Artifacts = st
	svc.Audit = st
	svc.Worker = &app.Worker{Store: st, Fetcher: fake, Publisher: st, Clock: clock}
	actor := app.Actor{ID: "actor_ui", Rights: map[string]bool{"read": true, "plan": true}}
	// WHY dynamic host: the fixture binds an ephemeral loopback port and the
	// browser sends Host/Origin/CSRF like a real embedded host application.
	mux := http.NewServeMux()
	srv := httptest.NewUnstartedServer(mux)
	host := srv.Listener.Addr().String()
	uiHandler, err := dashboard.NewHandlerWithOptions("/ui/", dashboard.Options{
		APIBase: "", CSRFToken: "tok",
	})
	if err != nil {
		t.Fatal(err)
	}
	apiHandler := transport.NewSecureHandler(svc, func(*http.Request) app.Actor { return actor },
		transport.HandlerOptions{
			AllowedHosts: []string{host}, AllowedOrigins: []string{"http://" + host}, CSRFToken: "tok",
		})
	mux.Handle("/ui/", uiHandler)
	mux.Handle("/api/v1/", apiHandler)
	srv.Start()
	t.Cleanup(srv.Close)
	return srv, fake
}
