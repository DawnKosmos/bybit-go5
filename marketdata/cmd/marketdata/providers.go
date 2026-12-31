package main

// Provider-Registrierung (Provider-Plan P1/P4 + Binance.US): eine
// zentrale, testbare Verdrahtung statt implizitermain.go-Schleifen.
// WHY eigene Datei: Registry, Fetcher- und Discovery-Zuordnung werden
// deterministisch gegen Regression geprüft (Dashboard-Providerliste
// kommt ausschließlich aus capabilities_list).
import (
	"fmt"
	"strings"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/providers/binance"
	"github.com/DawnKosmos/bybit-go5/marketdata/providers/bybit"
	"github.com/DawnKosmos/bybit-go5/marketdata/providers/dukascopy"
	"github.com/DawnKosmos/bybit-go5/marketdata/providers/fred"
	"github.com/DawnKosmos/bybit-go5/marketdata/providers/hydromancer"
)

func registerProviders(enabledRaw string, envPresent func(string) bool) (*app.ProviderRegistry, map[string]app.JobFetcher, map[string]func() ([]app.InstrumentInfo, error), error) {
	bybitAdapter := &bybit.Adapter{BaseURL: "https://api.bybit.com"}
	binanceAdapter := &binance.Adapter{BaseURL: binance.DefaultBaseURL}
	// WHY Binance.US als eigene Registry-Instanz: eigener Endpunkt,
	// eigene Provider-/Capability-IDs, kein Copy-Paste (parametrisierter
	// Adapter), kein B2-Live-PASS, keine Endpunkt-Paritätsbehauptung.
	binanceUSAdapter := &binance.Adapter{
		BaseURL:    binance.BinanceUSBaseURL,
		ProviderID: binance.BinanceUSProviderID,
	}
	registry := app.NewProviderRegistry()
	registry.EnvPresent = envPresent
	enabled := map[string]bool{}
	if raw := strings.TrimSpace(enabledRaw); raw != "" {
		for _, id := range strings.Split(raw, ",") {
			if id = strings.TrimSpace(id); id != "" {
				enabled[id] = true
			}
		}
	}
	adapters := []app.ProviderAdapter{
		bybitAdapter, binanceAdapter, binanceUSAdapter,
		fred.NewAdapter(), hydromancer.NewAdapter(), dukascopy.NewAdapter(),
	}
	for _, a := range adapters {
		if len(enabled) > 0 && !enabled[a.ID()] {
			continue
		}
		if err := registry.Register(a); err != nil {
			return nil, nil, nil, fmt.Errorf("register provider %s: %w", a.ID(), err)
		}
	}
	fetchers := map[string]app.JobFetcher{}
	discoveries := map[string]func() ([]app.InstrumentInfo, error){}
	// WHY nur Bars-Pfade in den Worker: FRED ist Adapter-only
	// (Family macro, pipelineEnabled=false) und hat keinen Fetcher.
	for _, a := range adapters {
		if _, ok := registry.Adapter(a.ID()); !ok {
			continue
		}
		switch v := a.(type) {
		case *bybit.Adapter:
			fetchers[a.ID()] = v
			discoveries[a.ID()] = v.SpotInstruments
		case *binance.Adapter:
			fetchers[a.ID()] = v
			discoveries[a.ID()] = v.SpotInstruments
		}
	}
	return registry, fetchers, discoveries, nil
}
