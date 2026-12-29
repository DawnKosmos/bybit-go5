package app

import (
	"strings"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// ProviderPort is the consumer-side port for provider reads (A3).
// WHY at the consumer: providers/bybit implements it; the service never
// imports a concrete provider (01 boundary: app kennt nur domain + Ports).
type ProviderPort interface {
	SpotInstruments() ([]InstrumentInfo, error)
	FieldCatalog() []FieldInfo
}

type InstrumentInfo struct {
	InstrumentID   string `json:"instrumentId"`
	Symbol         string `json:"symbol"`
	MarketType     string `json:"marketType,omitempty"`
	BaseAsset      string `json:"baseAsset,omitempty"`
	QuoteAsset     string `json:"quoteAsset,omitempty"`
	PriceTick      string `json:"priceTick,omitempty"`
	MinOrderAmount string `json:"minOrderAmount,omitempty"`
	ListingEpoch   string `json:"listingEpoch,omitempty"`
	Status         string `json:"status"`
	Version        int64  `json:"version"`
}

type FieldInfo struct {
	FieldID string   `json:"fieldId"`
	Path    string   `json:"path"`
	Types   []string `json:"types"`
	Unit    string   `json:"unit"`
	Status  string   `json:"status"`
}

type InstrumentsResult struct {
	Items []InstrumentInfo `json:"items"`
}

type FieldsResult struct {
	Items []FieldInfo `json:"items"`
}

func (s *Service) handleProvider(op Operation, params map[string]any) (any, *domain.AppError) {
	// WHY snapshot branch first: observed fields are read from the
	// stored snapshot raw (A5), so fields_list needs no provider there.
	if op.ID == "fields_list" {
		if snap := paramString(params, "snapshotId"); snap != "" && s.Snapshot != nil {
			fields, err := s.Snapshot.RawFields(snap)
			if err != nil {
				return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
			}
			return FieldsResult{Items: fields}, nil
		}
	}
	if s.Provider == nil {
		return nil, domain.Unavailable(op.ID + " (no provider configured)")
	}
	switch op.ID {
	case "instruments_list":
		items, err := s.Provider.SpotInstruments()
		if err != nil {
			return nil, &domain.AppError{Code: domain.ErrProviderDown, Message: err.Error(), Retryable: true}
		}
		if q, ok := params["search"].(string); ok && q != "" {
			filtered := items[:0]
			for _, it := range items {
				if strings.Contains(strings.ToUpper(it.Symbol), strings.ToUpper(q)) {
					filtered = append(filtered, it)
				}
			}
			items = filtered
		}
		if catalog, ok := s.Coverage.(interface {
			RegisterDiscoveredInstruments([]InstrumentInfo) error
		}); ok {
			if err := catalog.RegisterDiscoveredInstruments(items); err != nil {
				return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
			}
		}
		return InstrumentsResult{Items: items}, nil
	case "fields_list":
		if snap := paramString(params, "snapshotId"); snap != "" && s.Snapshot != nil {
			fields, err := s.Snapshot.RawFields(snap)
			if err != nil {
				return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
			}
			return FieldsResult{Items: fields}, nil
		}
		return FieldsResult{Items: s.Provider.FieldCatalog()}, nil
	}
	return nil, domain.Unavailable(op.ID)
}
