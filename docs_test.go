package bybit

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/DawnKosmos/bybit-go5/models"
)

// Fixtures are copied from the pinned documentation. Strict decoding catches
// lost fields as well as type mismatches; the expected checks catch extra layers.
func TestDocumentedOrderResponses(t *testing.T) {
	factories := map[string]func() any{
		"PostOrderCreateResponse":                func() any { return &models.Response[models.PostOrderCreateResponse]{} },
		"PostOrderCancelResponse":                func() any { return &models.Response[models.PostOrderCancelResponse]{} },
		"PostOrderAmendResponse":                 func() any { return &models.Response[models.PostOrderAmendResponse]{} },
		"PostOrderCancelAllResponse":             func() any { return &models.Response[models.PostOrderCancelAllResponse]{} },
		"PostOrderCreateBatchResponse":           func() any { return &models.ResponseBatch[models.PostOrderCreateBatchResponse]{} },
		"PostOrderAmendBatchResponse":            func() any { return &models.ResponseBatch[models.PostOrderAmendBatchResponse]{} },
		"PostOrderCancelBatchResponse":           func() any { return &models.ResponseBatch[models.PostOrderCancelBatchResponse]{} },
		"GetOrderRealtimeResponse":               func() any { return &models.Response[models.GetOrderRealtimeResponse]{} },
		"GetOrderHistoryResponse":                func() any { return &models.Response[models.GetOrderHistoryResponse]{} },
		"GetExecutionListResponse":               func() any { return &models.Response[models.GetExecutionListResponse]{} },
		"PostOrderPreCheckResponse":              func() any { return &models.Response[models.PostOrderPreCheckResponse]{} },
		"GetOrderSpotBorrowCheckResponse":        func() any { return &models.Response[models.GetOrderSpotBorrowCheckResponse]{} },
		"PostOrderDisconnectedCancelAllResponse": func() any { return &models.Response[models.PostOrderDisconnectedCancelAllResponse]{} },
		"GetMarketOrderbookResponse":             func() any { return &models.Response[models.GetMarketOrderbookResponse]{} },
		"GetMarketInstrumentsInfoLinearResponse": func() any { return &models.Response[models.GetMarketInstrumentsInfoLinearResponse]{} },
		"GetMarketInstrumentsInfoSpotResponse":   func() any { return &models.Response[models.GetMarketInstrumentsInfoSpotResponse]{} },
		"GetMarketInstrumentsInfoOptionResponse": func() any { return &models.Response[models.GetMarketInstrumentsInfoOptionResponse]{} },
		"GetMarketTickersLinearResponse":         func() any { return &models.Response[models.GetMarketTickersLinearResponse]{} },
		"GetMarketTickersSpotResponse":           func() any { return &models.Response[models.GetMarketTickersSpotResponse]{} },
		"GetMarketTickersOptionResponse":         func() any { return &models.Response[models.GetMarketTickersOptionResponse]{} },
	}
	paths, err := filepath.Glob("testdata/docs/*.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("missing documentation fixtures")
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var fixture struct {
				Source   string
				Type     string
				Response json.RawMessage
			}
			if err := json.Unmarshal(data, &fixture); err != nil {
				t.Fatal(err)
			}
			factory, ok := factories[fixture.Type]
			if !ok {
				t.Fatalf("missing factory for %s", fixture.Type)
			}
			decoder := json.NewDecoder(bytes.NewReader(fixture.Response))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(factory()); err != nil {
				t.Fatalf("%s: %v", fixture.Source, err)
			}
		})
	}
}
