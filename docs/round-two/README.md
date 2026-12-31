# Round two · Einstieg für den Codingagenten

**Status Planung.** Kein Implementierungsauftrag. Basis [plan/round-one bei ee3443f](https://github.com/peterQpan/bybit-go5/commit/ee3443f4983dbccc3c102d49708ba0e1474bbb94). Bestehende Bibliothek und bestehende CSV-Nutzung bleiben eigenständig.

Das erste nutzbare Ergebnis ist eine lokale historische Datenlinie für öffentliche Bybit-Spot-Minutenkerzen. Sie führt vom bestätigten Instrument über vollständige Rohantworten und versionierte Parquet-Daten bis zum reproduzierbaren Ausschnitt. Dashboard und MCP bedienen denselben Dienst. Das vollständige Provider-Inventar beginnt mit dem ersten Adapter. Die Umsetzung einzelner Fähigkeiten wird getrennt nachgewiesen.

## Lesereihenfolge

- [01 · Architektur und Entscheidungen](01-architektur.md)
- [02 · Datenverträge und Invarianten](02-daten.md)
- [03 · Gemeinsamer Anwendungsvertrag v1](03-operationen.md)
- [04 · Qualität, Analyse und Datenprodukte](04-analyse.md)
- [05 · Dashboard als lokale Arbeitsfläche](05-dashboard.md)
- [06 · Umsetzung in prüfbaren Arbeitspaketen](06-umsetzung.md)
- [07 · Audit und Auflösung](07-audit.md)
- [08 · Maintainer-Ergebnis zum Planstand](08-maintainer-result.md) — historische Preflightbefunde
- [09 · Verbindliche Übergabe- und Entscheidungsverträge](09-handoff-contract.md) — normative Auflösung von 08; bei verkürzten älteren Aussagen gilt diese Präzisierung.
- [A0 · Baseline- und Inventurprotokoll](A0-baseline.md) — Ist-Stand auf `dev/data-monster`, Capture-Probe und offene Blocker (keine Produktänderung)

## Erster Arbeitsauftrag nach gesonderter Beauftragung

1. Auftrag, erlaubten Branch, Ausführungsumgebung, Paketnummer und Netzfreigabe prüfen. Ohne Freigabe nur lokale Fixtures. Keine echten Providerabrufe aus Tests oder beim Start. Keine Schlüssel, Konten, kostenpflichtigen Dienste oder Handelsaktionen verwenden.
2. Bei einem ausdrücklichen Gesamtauftrag mit A0 aus 06 beginnen und entlang der Paketgates nach 09 fortfahren; keine erneute Einzelbeauftragung innerhalb des freigegebenen Umfangs erforderlich. Bei Teilauftrag Voraussetzungen nachweisen. Nur den beauftragten Umfang bearbeiten. Bestehende Änderungen respektieren. Keine unabhängigen Reparaturen.
3. Pro Paket zuerst den kleinsten fehlschlagenden Akzeptanzfall festhalten, dann den durchgängigen Pfad bauen und Negativfälle prüfen. Abhängigkeiten ausschließlich über die benannten Grenzen führen. Jede neue Fähigkeit braucht Registereintrag, Test, Rechteentscheidung und sichtbaren Prüfstand.
4. Vor Übergabe getrennt je Modul Build, vet, ausschließlich positiv geprüfte Offline-Tests gemäß 09 (kein pauschaler Root-Testlauf) und bei Nebenläufigkeit Race-Prüfung auswerten. Bei Webänderungen zusätzlich Typprüfung, Produktionsbuild, Komponenten- und Browserablauf. Fehlende Voraussetzungen benennen. Ausgangsfehler von Regressionen trennen.
5. Bei Widerspruch mit Datenverlust, Vertragsbruch, Kosten oder erweiterten Rechten betroffenen Pfad stoppen und Entscheidung einholen. Ein Vorschlag im Plan ist keine Freigabe.

## Was aus Round one wo geprüft wird

| Ausgangsdokument | Ziel und Abnahme |
|---|---|
| [acceptance](../round-one-acceptance.md) | 06 · E1–E8 |
| [analytics-charts](../round-one-analytics-charts.md) | 04/05 · A6 und A8 |
| [completeness](../round-one-completeness.md) | 02/04 · A3, E2 und B1 |
| [curation-decisions](../round-one-curation-decisions.md) | 02/04 · A0, E6 und E8 |
| [dashboard](../round-one-dashboard.md) | 05 · A8 |
| [development-discovery](../round-one-development-discovery.md) | 01/02 · A3 und B1 |
| [input-api-maintenance-skill](../round-one-input-api-maintenance-skill.md) | 06 · A3 und Wiederholungsnachweis |
| [inventory-and-ideas](../round-one-inventory-and-ideas.md) | 01/06 · A0, A3 und B1 |
| [market-data-plan](../round-one-market-data-plan.md) | 01/02/04 · A1 bis B2 |
| [mcp](../round-one-mcp.md) | 03 · A7 und E4 |
| [provider-map](../round-one-provider-map.md) | 01/02 · A3, B1 und B2 |

## Grenzen der Planung

Keine Live-Verifikation, keine Performance-Messung, kein belegter CSV-Verbrauchertest. Die Provider-Karte ist eine Recherchegrundlage. Bibliotheken und Startbudgets sind konkrete Planentscheidungen mit späterem Prüfpunkt. Die erste vertikale Abnahme ersetzt weder den Kompatibilitätsnachweis noch die vollständige Umsetzung des Provider-Angebots.
