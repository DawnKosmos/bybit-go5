package fred

import "github.com/DawnKosmos/bybit-go5/marketdata/app"

// Capability-IDs (Provider-Adapter-Plan P4, §4.2). WHY stabile IDs statt
// Endpunkt-String: Registry, Dashboard und Tests binden an dieselbe ID;
// die Familie "macro" bleibt bewusst außerhalb der Bars-Pipeline (§7.4).
const (
	SearchCapabilityID       = "fred.series.search"
	MetadataCapabilityID     = "fred.series.metadata"
	ObservationsCapabilityID = "fred.series.observations"

	DefaultBaseURL = "https://api.stlouisfed.org/fred"
	KeyEnvName     = "FRED_API_KEY"
	maxCaptureBody = 8 << 20 // 8 MiB: RAW-Beleg begrenzt (02 F2)
)

func descriptor(capabilityID, unit, doc, evidence, notes string) app.CapabilityDescriptor {
	// WHY Implementierung und Zugang getrennt: status=implemented
	// beschreibt den Offline-Adapter, accessStatus wird aus FRED_API_KEY
	// zur Laufzeit berechnet; liveStatus bleibt NOT_RUN bis eine belegte
	// Live-Probe läuft (§4.2). Keine Pipeline-Freigabe: Makro ist nicht Bars.
	return app.CapabilityDescriptor{
		CapabilityID:   capabilityID,
		ProviderID:     "fred",
		Family:         "macro",
		Market:         "macro",
		Transport:      "https-rest",
		Unit:           unit,
		Access:         "api_key",
		AuthEnvNames:   []string{KeyEnvName},
		Status:         "implemented",
		LiveStatus:     "NOT_RUN",
		EvidenceID:     evidence,
		DocumentPath:   doc,
		DocumentStand:  "2026-12-25 Primärquellenverweis round-one-provider-map.md; Schema/Rate-Limits nicht erneut live verifiziert",
		Notes:          notes,
		DisabledReason: "Adapter-only: keine Fetch-/Bar-Pipeline; " + KeyEnvName + " erforderlich",
	}
}

// Capabilities meldet die dokumentierten FRED-Fähigkeiten an die Registry.
func Capabilities() []app.CapabilityDescriptor {
	return []app.CapabilityDescriptor{
		descriptor(SearchCapabilityID, "series-metadata",
			"https://fred.stlouisfed.org/docs/api/fred/series_search.html",
			"p4-offline-fred-search#adapter_test",
			"GET /series/search?search_text=...; Serien-Discovery, kein Instrument im Bars-Sinn"),
		descriptor(MetadataCapabilityID, "series-metadata",
			"https://fred.stlouisfed.org/docs/api/fred/series.html",
			"p4-offline-fred-series#adapter_test",
			"GET /series?series_id=...; Einheiten, Frequenz und Beobachtungsfenster"),
		descriptor(ObservationsCapabilityID, "observation-value",
			"https://fred.stlouisfed.org/docs/api/fred/series_observations.html",
			"p4-offline-fred-observations#adapter_test",
			"GET /series/observations; realtime_start/realtime_end als Vintage-Fenster, value='.' = fehlend"),
	}
}
