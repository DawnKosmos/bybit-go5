# Fixplan für unklare Angaben in der Instrumentkarte

Basis ist dev/data-monster ab fa8a8fc. Dieser Plan betrifft die Instrumentliste, die offene Karte und ihre Abruf- und Exportfreigaben. Die Umsetzung erfolgt in der folgenden Reihenfolge.

## 1. Zustände der Karte aus den Abfragen ableiten

In dashboard/src/components/infocard/InfoCard.tsx die Ergebnisse von snapshots_list, coverage_get, fields_list und quality_get je Bereich auswerten. Während der Erstanfrage „Wird geladen“ zeigen. Bei Fehler die betroffene Abfrage mit Fehlermeldung und lokalem Wiederholen anbieten. Eine erfolgreiche leere Antwort gesondert behandeln. Bei einem fehlgeschlagenen Refresh alte Werte als veraltet markieren und abhängige Aktionen bis zur erneuten Bestätigung sperren.

In model.ts erzeugt aggregatePresence für jedes angefragte Feld einen Eintrag, auch ohne Messung. Damit überspringt FieldPresence.tsx über p?.text den vorhandenen Ersatztext. Vor der Feldauswertung den Zustand des gewählten Stands prüfen.

| Befund | Anzeige und Handlung |
|---|---|
| Keine Stände zur Serie | Einmal „Noch keine Daten gespeichert“ und die passende Abrufaktion zeigen. Felddefinitionen bleiben lesbar. |
| Stände nur außerhalb des Fensters | Vorhandene Zeitgrenzen mit UTC und Aktion „Zeitraum anpassen“ zeigen. |
| Überlappung oder unpassender gewählter Stand | Grund aus resolveSnapshots anzeigen. Standwahl ermöglichen und Export sperren. |
| Feldkatalog leer | „Quelle meldet keine Felddefinitionen“ mit Quelle und erneuter Abfrage. |
| Messung ohne Zeilen | „Keine auswertbaren Zeilen im gewählten Stand“ einmal für den betroffenen Bereich. |
| Einzelner Abschnitt fehlt oder ist fehlerhaft | „Teilweise geprüft“ mit geprüften und erwarteten Abschnitten. Keine vollständige Belegung behaupten. |

## 2. Belastbare Feldwerte liefern

In compute/quality.go und app/analyze_handlers.go für field-missing eine stabile Feldkennung und separate Zähler für fehlende und explizit leere Werte zurückgeben, auch bei null Zeilen. Bestehende Antwortfelder beibehalten. In model.ts strukturierte Werte bevorzugen. Alte Antworten nur bei eindeutig auswertbarem reason zuordnen. Der aktuelle reguläre Ausdruck verliert „no observed rows“, weil die Feldkennung fehlt.

Prüfen, dass jede Kombination aus angefragtem Stand und Feld genau einmal zur Summe beiträgt. Vorhandene Nullwerte zählen wie andere Zahlen. Fehlend, explizit leer und ungeprüft bleiben unterscheidbar. openTime aus dem tatsächlichen Zeitstempel prüfen. Die Parquet-Präsenzmaske enthält nur open bis turnover. Eine fachliche Erklärung für fehlendes Volumen nur bei belegter Markt- oder Quelleneigenschaft zeigen.

## 3. Listing und Bestand konsistent behandeln

Sources.tsx und InfoCard.tsx verwenden dieselbe Anzeige für Handelsbeginn. Bei Bybit-Spot ohne bestätigten Start die leere Listenspalte ausblenden und den Quellenhinweis einmal in der Karte zeigen. Frühester lokaler Nachweis und Listing sind getrennte Angaben. Alte Kataloge können für BTCUSDT, ETHUSDT und SOLUSDT einen früher künstlich gesetzten Start „Starttag minus 365 Tage“ enthalten. Herkunft prüfen. Ohne Herkunftsnachweis keine historische Grenze daraus ableiten. Vorhandene Originalwerte und gespeicherte Bars erhalten.

In storage/coverage.go und app/a7_handlers.go Lesefehler, fehlende Registrierung und fehlendes Listing getrennt zurückgeben. Beobachtete eindeutige Minuten und Duplikate auch ohne Nenner liefern. Bei einem vollständig belegten, minutengenauen Spot-Fenster den Nachweis über das Raster führen. Bei unklarer Erwartung den bestätigten Umfang und die offene Ursache nennen. Keine erfundene Quote. Abdeckung und Analyse gegen dieselbe Evidenz prüfen.

In StockBar.tsx, gates.ts und InfoActions.tsx denselben konkreten Grund für Anzeige und Freigabe verwenden. Ein expliziter begrenzter Abruf darf nur bei bestätigter Spot-Zuordnung und fehlendem Listing starten. Bei fehlender Antwort, Lesefehler oder unbekannter Serie die passende Korrektur anzeigen. Vor dem Start inzwischen gespeicherte Minuten auslassen oder neu planen. Nach Jobende die neuen Werte abwarten. Bei leerem Provider-Ergebnis „Keine Daten im angefragten Zeitraum geliefert“ anzeigen. Export weiterhin nur für vollständige, eindeutige und erfolgreich geprüfte Stände erlauben.

## 4. Abnahme im Dashboard

- Frischer Katalog mit ADAUSDT, 60 Minuten, ohne Listing. Erst eine Leermeldung, nach Abruf 60 belegte Minuten und eine lesbare Datei mit 60 Datenzeilen. Wiederholung ohne weiteren Providerabruf.
- Teilbestand von 20 Minuten, dann 40 Minuten nachladen. Eine fehlerhafte Qualitätsantwort darf keine vollständige Belegung ergeben.
- Getrennte Fälle für 0, fehlend, null, fehlende Messzeile, leere Liste, HTTP-Fehler, altes Listing und Zeitraum außerhalb der Stände. Bei jedem Fall sichtbare Ursache und passende Aktion prüfen.
- Während laufender Abfrage Symbol und Fenster wechseln. Die neue Karte darf keine verspäteten Ergebnisse übernehmen.
- Go-Tests im Modul, Dashboard-Build und Frontendtests ausführen. Anschließend den Klickpfad im eingebetteten Dashboard einschließlich Download prüfen. Simulierte und echte Providerantworten im Ergebnis kennzeichnen.

## Abnahme-Stand (2026-12-30, Umsetzung auf dev/data-monster)

- §§1–3 umgesetzt und lokal committet (`dd605a9`, `8600c76`, `fd383c0`): Abschnittszustände mit Wiederholung/Veraltet-Sperre und „Teilweise geprüft“; strukturierte Feldzähler (`fieldId`, `missingCount`, `nullCount`, `observedRows`) auch bei 0 Zeilen; getrennte Listing-Evidenz (`confirmed|missing_listing|not_registered|read_error`) mit bestätigtem Umfang auch ohne Nenner; einheitliche Freigabe-Gründe in Anzeige und Gates; leere Listing-Spalte in der Liste ausgeblendet, Quellenhinweis einmal in der Karte.
- Belege: `go test ./...` in `marketdata/` grün (alle Pakete inkl. acceptance), Dashboard-Tests 28/28 grün, `npm run build` grün; alle berührten Dateien ≤300 Zeilen (Modularisierung: `coverage.ts`, `presence.ts`, `SectionStatus.tsx`, `exportflow.ts`, `ActionSections.tsx`, `actiongates.ts`, `coverage_handlers.go`).
- Live-Pfad (neues Binary, leerer Datenstand): Dashboard `/ui/` 200; `coverage_get` für unbekannte Serie liefert `listingState:"not_registered"` mit eigenem Grund — simuliert/lokal belegt.
- **Echt-Provider-Abnahme offen (Geo-Block):** `instruments_list` gegen Bybit antwortet vom hiesigen Egress mit `403` (Amazon CloudFront, „block access from your country“). Die Meldung zeigt jetzt Status + Grund (`PROVIDER_DOWN … status 403 … CloudFront …`) statt eines verdeckten Decode-Fehlers. Die Live-Fälle aus §4 (frischer ADAUSDT-Abruf mit 60 Minuten, Download lesbarer Datei) sind erst mit Egress in erlaubter Region prüfbar; simulierte Fälle laufen über die acceptance-Suite.

## Referenzen

[Bybit-Instrumente](https://bybit-exchange.github.io/docs/v5/market/instrument) · [Bybit-Kline](https://bybit-exchange.github.io/docs/v5/market/kline) · [Dashboard-Vertrag](05-dashboard.md) · [Download- und Bestandsregeln](download-infokarte-plan.md)
