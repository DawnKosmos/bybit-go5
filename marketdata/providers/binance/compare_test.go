package binance_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/providers/binance"
	"github.com/DawnKosmos/bybit-go5/marketdata/providers/bybit"
	"github.com/DawnKosmos/bybit-go5/marketdata/storage"
)

// B2 source comparison (06 B2): both providers materialize the same
// domain.Bar rows through the same ports — no UI/service special case.
// Provenance stays separate: raw captures differ byte-wise while the
// materialized bars (and their Parquet profile) are identical for
// identical source values. Units: both spot series are base/quote
// (BTC/USDT), bound by the series id the caller chooses.

func fixedSrv(t *testing.T, path, payload string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != path {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, payload)
	}))
}

func TestB2SourceComparisonSameContract(t *testing.T) {
	bybitPayload := `{"retCode":0,"retMsg":"OK","result":{"category":"spot","symbol":"BTCUSDT","list":[
	["1767225600000","100","101","99","100.5","1.25","125.625"],
	["1767225660000","101","102","100.5","101.5","1.5","152.25"]]}}`
	binancePayload := `[[1767225600000,"100","101","99","100.5","1.25",1767225659999,"125.625",5,"0.8","80.4","0"],
[1767225660000,"101","102","100.5","101.5","1.5",1767225719999,"152.25",7,"1","101.5","0"]]`
	bsrv := fixedSrv(t, "/v5/market/kline", bybitPayload)
	defer bsrv.Close()
	nsrv := fixedSrv(t, "/api/v3/klines", binancePayload)
	defer nsrv.Close()
	now := time.UnixMilli(1767225900000).UTC()
	ba := &bybit.Adapter{BaseURL: bsrv.URL, Now: func() time.Time { return now }}
	na := &binance.Adapter{BaseURL: nsrv.URL, Now: func() time.Time { return now }}
	start := time.UnixMilli(1767225600000).UTC()
	end := time.UnixMilli(1767225720000).UTC()
	ctx := context.Background()
	bpage, err := ba.FetchSpotKlinePage(ctx, "series_cmp", "BTCUSDT", start, end)
	if err != nil {
		t.Fatal(err)
	}
	nbars, ncap, err := na.FetchKlines(ctx, "series_cmp", "BTCUSDT", start, end)
	if err != nil {
		t.Fatal(err)
	}
	// Provenance separate: wire bytes differ.
	if bytes.Equal(bpage.Capture.Body, ncap.Body) {
		t.Fatal("raw captures of different providers must differ")
	}
	if len(bpage.Bars) != 2 || len(nbars) != 2 {
		t.Fatalf("bar counts differ: bybit=%d binance=%d", len(bpage.Bars), len(nbars))
	}
	for i := range bpage.Bars {
		b, n := bpage.Bars[i], nbars[i]
		if b.OpenTime != n.OpenTime || b.Open != n.Open || b.High != n.High || b.Low != n.Low ||
			b.Close != n.Close || b.Volume != n.Volume || b.Turnover != n.Turnover {
			t.Fatalf("bar %d contract mismatch:\n bybit=%+v\n binance=%+v", i, b, n)
		}
	}
	// Same materialized profile: Parquet bytes equal for equal values
	// (profiles are snapshot-based, provider-independent — A5).
	var bb, nb bytes.Buffer
	if err := storage.WriteBarsParquet(&bb, bpage.Bars); err != nil {
		t.Fatal(err)
	}
	if err := storage.WriteBarsParquet(&nb, nbars); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bb.Bytes(), nb.Bytes()) {
		t.Fatalf("parquet profile bytes differ for identical bars (%d vs %d)", bb.Len(), nb.Len())
	}
	// Domain validation through the shared contract.
	for _, b := range append(append([]domain.Bar{}, bpage.Bars...), nbars...) {
		if err := b.Validate(domain.IntervalPT1M); err != nil {
			t.Fatal(err)
		}
	}
}
