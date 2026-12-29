package dukascopy

import "github.com/DawnKosmos/bybit-go5/marketdata/app"

// Blockierte Ziel-Capability (Provider-Adapter-Plan P6, §4.5).
// WHY blocked statt implementiert: round-one-provider-map.md belegt
// historische Tickdateien über S3 Requester Pays, aber nicht Bucket,
// Region, Objektpfad, bi5-/Kompressionsformat, Symbol-/Zeitzonen-
// kodierung, AWS-Credential-Mechanismus oder Kostenbudget. Ohne
// verifizierten Vertrag gibt es keinen S3-Client und keine
// kostenauslösende Anfrage (§4.5/P6, §7.6).
const (
	TicksCapabilityID = "dukascopy.fx.ticks"

	missingContractReason = "Vertrag nicht primär verifiziert: S3-Bucket/Region/Objektpfad, bi5-/Kompressionsformat, Symbol- und Zeitzonenkodierung, AWS-Credentials und Requester-Pays-Kostenbudget offen; kein aktiver Client, keine kostenpflichtige Anfrage (Provider-Plan §4.5/P6)"
)

// Capabilities meldet den sichtbaren blocked-Eintrag an die Registry.
func Capabilities() []app.CapabilityDescriptor {
	return []app.CapabilityDescriptor{{
		CapabilityID:   TicksCapabilityID,
		ProviderID:     "dukascopy",
		Family:         "ticks",
		Market:         "fx",
		Transport:      "s3-requester-pays",
		Unit:           "tick",
		Access:         "requester_pays",
		Status:         "blocked",
		LiveStatus:     "NOT_RUN",
		DocumentPath:   "https://www.dukascopy.com/swiss/english/marketwatch/historical/",
		DocumentStand:  "2026-12-25 round-one-provider-map.md; Details nicht primär verifiziert (Web-Recherche blockiert)",
		Notes:          "Historische Tickdateien dokumentiert, Pfad/Format/Kosten offen",
		DisabledReason: missingContractReason,
	}}
}
