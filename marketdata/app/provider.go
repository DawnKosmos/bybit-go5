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
	// WHY additive Bindung (Provider-Plan §4.5): jede Instrumentenzeile
	// trägt Provider, Capability und die opaque SeriesID. instrumentId
	// und seriesId bleiben verschiedene Bezeichner; bestehende IDs und
	// der JSON-Bestand bleiben unverändert kompatibel.
	ProviderID   string `json:"providerId,omitempty"`
	CapabilityID string `json:"capabilityId,omitempty"`
	SeriesID     string `json:"seriesId,omitempty"`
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
	// WHY Registry-Routing vor Legacy-Port: mit ProviderRegistry löst
	// (providerId, capabilityId) den Adapter; ohne Params gilt der
	// registrierte bybit.bars-Default (Bestandskompatibilität). Unbekannte
	// IDs schlagen hart fehl — nie still auf einen anderen Provider
	// ausweichen (fail-closed, §4.5). Ohne Registry bleibt s.Provider
	// der Kompatibilitätsweg für bestehende Verdrahtungen/Tests.
	type instrumentSource interface {
		Instruments(capabilityID string) ([]InstrumentInfo, error)
		FieldCatalog(capabilityID string) []FieldInfo
	}
	var src instrumentSource
	var desc CapabilityDescriptor
	providerID := paramString(params, "providerId")
	capabilityID := paramString(params, "capabilityId")
	if s.Providers != nil {
		a, d, rerr := s.Providers.Resolve(providerID, capabilityID)
		if providerID == "" && capabilityID == "" {
			a, d, rerr = s.Providers.Resolve("bybit", "")
		}
		if rerr != nil {
			// Legacy-Fallback nur, wenn gar keine Registry-Route existiert
			// und explizite Params fehlen: alte Verdrahtung ohne Registry.
			if (providerID != "" || capabilityID != "") || s.Provider == nil {
				return nil, domain.InvalidInput("providerId/capabilityId", rerr.Error())
			}
		} else {
			src, desc = a, d
			if op.ID == "instruments_list" {
				// WHY Access-Gate vor Netz: fehlender Key oder fehlender
				// Vertrag ⇒ sichtbarer Grund, kein Netzwerkversuch
				// (Plan §4.1/§4.5). blocked hat keinen aktiven Client.
				if status, reason := s.Providers.AccessStatusOf(desc); status != "ready" {
					return nil, domain.Unavailable(status + ": " + reason)
				}
			}
		}
	}
	if src == nil {
		if s.Provider == nil {
			return nil, domain.Unavailable(op.ID + " (no provider configured)")
		}
		src = legacyProvider{port: s.Provider}
		desc = CapabilityDescriptor{ProviderID: "bybit", CapabilityID: "bybit.spot.bars.pt1m"}
	}
	switch op.ID {
	case "instruments_list":
		items, err := src.Instruments(desc.CapabilityID)
		if err != nil {
			return nil, &domain.AppError{Code: domain.ErrProviderDown, Message: err.Error(), Retryable: true}
		}
		// WHY Stempeln (Plan §4.5): jede Zeile trägt ihre Bindung
		// (Provider/Capability/SeriesID), damit Plan und Fetch sie
		// persistieren können — keine Semantik aus ID-Präfixen ableiten.
		for i := range items {
			if items[i].ProviderID == "" {
				items[i].ProviderID = desc.ProviderID
			}
			if items[i].CapabilityID == "" {
				items[i].CapabilityID = desc.CapabilityID
			}
			if items[i].SeriesID == "" {
				items[i].SeriesID = items[i].InstrumentID
			}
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
		return FieldsResult{Items: src.FieldCatalog(desc.CapabilityID)}, nil
	}
	return nil, domain.Unavailable(op.ID)
}

// legacyProvider adaptiert den alten ProviderPort (SpotInstruments/
// FieldCatalog ohne Capability) auf die Registry-Schnittstelle.
// WHY Brücke statt Umbau aller Aufrufer: bestehende Verdrahtungen und
// Test-Doubles ohne Registry bleiben bis zur vollständigen Migration
// funktionsfähig (P1-Schritt, kein stiller Bruch).
type legacyProvider struct{ port ProviderPort }

func (l legacyProvider) Instruments(string) ([]InstrumentInfo, error) {
	return l.port.SpotInstruments()
}

func (l legacyProvider) FieldCatalog(string) []FieldInfo {
	return l.port.FieldCatalog()
}
