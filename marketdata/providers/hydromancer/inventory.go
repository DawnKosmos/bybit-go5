package hydromancer

import "github.com/DawnKosmos/bybit-go5/marketdata/app"

// Blockierte Ziel-Capabilities (Provider-Adapter-Plan P5, §4.5).
// WHY blocked statt implementiert: round-one-provider-map.md belegt
// nur die Existenz der Datenfamilien (1s-OHLCV Hyperliquid,
// partitioniertes Parquet, Fills, Orderbuch-Snapshots), aber nicht
// Endpunkt-/Dateipfade, Authentifizierung, Parquet-Schema, Kosten oder
// Markt-/Symbolabdeckung. Ohne primär verifizierten Vertrag wird kein
// aktiver Client und kein erfundenes API-Schema ausgeliefert.
const (
	BarsCapabilityID  = "hydromancer.hyperliquid.bars.pt1s"
	FillsCapabilityID = "hydromancer.hyperliquid.fills"
	BookCapabilityID  = "hydromancer.hyperliquid.book.snapshot"

	missingContractReason = "Vertrag nicht primär verifiziert: Endpunkt-/Parquet-Pfad, Authentifizierung (HYDROMANCER_API_KEY unbelegt), Datums-/Symbolkodierung, Parquet-Schema, Abdeckung je Markt, Rate Limits und Kosten offen; kein aktiver Client (Provider-Plan §4.5)"
)

func descriptor(capabilityID, family, unit string) app.CapabilityDescriptor {
	return app.CapabilityDescriptor{
		CapabilityID:   capabilityID,
		ProviderID:     "hydromancer",
		Family:         family,
		Market:         "hyperliquid",
		Transport:      "https-parquet",
		Unit:           unit,
		Access:         "api_key",
		AuthEnvNames:   []string{"HYDROMANCER_API_KEY"},
		Status:         "blocked",
		LiveStatus:     "NOT_RUN",
		DocumentPath:   "https://hydromancer.xyz/hyperliquid-historical-data",
		DocumentStand:  "2026-12-25 round-one-provider-map.md; Details nicht primär verifiziert (Web-Recherche blockiert)",
		Notes:          "Datenfamilie dokumentiert, Zugangsweg und Format offen",
		DisabledReason: missingContractReason,
	}
}

// Capabilities meldet die sichtbaren blocked-Einträge an die Registry.
func Capabilities() []app.CapabilityDescriptor {
	return []app.CapabilityDescriptor{
		descriptor(BarsCapabilityID, "bars", "pt1s-ohlcv"),
		descriptor(FillsCapabilityID, "trades", "fill"),
		descriptor(BookCapabilityID, "book", "snapshot"),
	}
}
