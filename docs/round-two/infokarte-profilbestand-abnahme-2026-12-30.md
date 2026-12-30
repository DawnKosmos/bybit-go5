# Abnahme · Infokarte Profilbestand und zwei Ladeaktionen

Datum: 30.12.2026 · Branch `dev/provider-adapters` · Umsetzung zu `infokarte-profilbestand-und-laden.md`

## Geprüfte Profile und Wege

| Profil | Zielbindung | Bestandsquelle | Ladeweg |
|---|---|---|---|
| `parquet` | Schlüssel aus Provider/Capability/Serie/Intervall/Profil/Parametern/Feldschema | verifizierte Bar-Katalogzeilen + eigene Publikationen | `profile_load` (`missing`/`full`) |
| `new-csv` | identisch, eigenes Feld-Schema | ausschließlich eigene verifizierte Publikationen | `profile_load` (`missing`/`full`) |
| `ml-parquet` | identisch, ML-Beispielschema | ausschließlich eigene verifizierte Publikationen | `profile_load` (`missing`/`full`) |

Rohdaten, Abrufjobs, Exportpläne und Treffer anderer Profile belegen keinen Zielbestand. Überlappende Publikationen werden nach `(seriesId, openTime)` zusammengeführt; neuere Publikationen gewinnen, gültige Werte bleiben erhalten. `0` ist ein Present-Messwert, `""` ein fehlender Einzelwert, eine fehlende Spalte `missing_column`, ein Lesefehler `unavailable` mit konkreter Quelle.

## Neue Operationen

- `profile_stock_get` (Right `read`): Zielstand, belegte Bereiche, bestätigte Lücken, Feldbelegung, Publikationen, Profilfeldregeln und Grund bei unklarer/fehlgeschlagener Messung.
- `profile_load` (Right `fetch`, `strategy: missing|full`, Pflicht-`idempotencyKey`): gemeinsamer Ablauf aus Zielprüfung, Re-Validierung, `Planner`/`Worker`-Abruf, Format-Rendering, CAS-Verifikation und atomarer Publikationsregistrierung. Doppelstart-Sperre pro Ziel/Zeitraum/Strategie; Progress alsterminaler `profile_load`-Job; Wiederholung desselben Idempotency-Keys liefert den terminalen Job zurück.

## Dashboard

Die Karte nutzt ausschließlich `profile_stock_get` für Balken und Feldbelegung. Profilwahl und Feldauswahl bilden den Abfrageschlüssel und das Ladeziel; beim Wechsel steht sofort „Bestand wird geprüft“, verspätete Antworten passen nicht zum neuen Schlüssel, fehlgeschlagene Aktualisierung markiert alte Werte als veraltet und sperrt Aktionen. Die Feldliste folgt dem Adapterkatalog plus Profilregeln, wählt Turnover bei Unterstützung standardmäßig, respektiert bewusste Abwahl und zeigt Einheiten, 8/10-Belegung, Sperrgründe und kontextbezogene Hilfe. Genau zwei Aktionen („Fehlende Daten laden“, „Vollständig laden“) rufen `profile_load` auf, binden Fortschritt an den gestarteten Auftrag und lesen nach bestätigter Speicherung den Zielstand neu. Technische IDs/Version stehen in „Technische Details“, „Trading“ wird zu „Handel aktiv“; verifizierte Projekt-/Emittentenquellen und die benannte redaktionelle Lücke (z. B. SOL) sowie die offene Spot-Turnover-Einheit laut Bybit V5 werden ausgewiesen. Separate Vorschau, Speicherung, Download und manuelle Standwahl entfallen in dieser Karte; andere Ansichten und Schnittstellen sind unverändert.

## Testergebnisse

- `go test ./... -count=1`: alle Pakete PASS (inkl. `profile_stock_test.go`, `profile_contract_test.go`, `profile_acceptance_test.go`, `transport/a7_test.go` mit 41 Operationen).
- `go vet ./...`: sauber; `go build ./...`: sauber.
- `npm test`: 43/43 PASS (neu: `profile.test.mjs`, `productKnowledge.test.mjs`).
- `npm run build`: PASS; `marketdata/dashboard/dist` neu gebaut und über `//go:embed dist` eingebunden.
- Eingebundene Karte über lokalen Loopback-Server durchgespielt: `/ui/` liefert das neue Bundle mit beiden Aktionen; `fields_list` liefert Turnover; `profile_stock_get` liefert `empty` mit konkretem Listing-Grund; `profile_load` mit unbestimmter Sollmenge failt closed als `INVALID_INPUT` mit Ursache.
- Reproduzierbare Testbestände decken ab: A=10/B=6/C=0 und Unabhängigkeit, 4 Zeilen + 2 Turnover-Werte nachladen ohne zweiten Provider-Abruf, wiederholter Vollabruf ohne Duplikate, Teilauswahl/angrenzender Zeitraum erhalten, Schreibfehler und fehlgeschlagener Abruf erhalten alten Bestand, nicht lesbares Artefakt sperrt Aktionen, Doppelstart gesperrt, Null vs. leer vs. fehlende Spalte vs. leerer Bestand.

## Nachtrag · Keine selbst gesetzte Budgetgrenze (30.12.2026)

Die zunächst gesetzte 100-Request-/512-MiB-Schranke wurde entfernt (`app/profile_fetch.go`, `app/profile_load.go`, `app/operations.go`, `InfoActions.tsx`). `profile_load` akzeptiert keinen `budget`-Parameter mehr; der Worker publiziert und checkpointet jede Provider-Seite im Parquet-Katalog, und ein erneuter Lauf lädt ausschließlich die verbleibenden Daten nach. Belege: `TestProfileLoadHasNoSelfImposedRequestBudget` (108 Seiten ohne `LIMIT`) und `TestProfileLoadResumesRemainingPagesFromCatalogAfterAbort` (Abbruch nach 2/3 Seiten → Fortsetzung holt genau 1 Seite). Reflexion und Grundsatz: [`keine-selbstgesetzten-budgets.md`](keine-selbstgesetzten-budgets.md).

## Nachtrag · NetworkError beim Laden/Download und ml-parquet (30.12.2026)

**Ursache:** Live-Versuch erzeugte 10 `http: panic serving`-Einträge um 01:59:08 im Serverlog. Ein Anbieter lieferte eine gültige, aber leere Seite (0 Bars, kein Fehler). `parquet-go` leitet das Schema erst beim ersten `Write` ab; `WriteBarsParquet` rief bei 0 Zeilen `Close()` auf einem nil-`ColumnWriters` auf (`storage/parquet.go:184`), sowohl aus `PublishBarsPage` als auch aus `renderProfileArtifact`. `net/http` schloss darauf die TCP-Verbindung ohne Antwort — im Browser ausschließlich `NetworkError when attempting to fetch resource`. Der betroffene Fetch-Job blieb `running` und wurde beim Neustart sichtbar als `failed · interrupted by restart` rekonstruiert.

**Umsetzung:**
- `storage/parquet.go` und `storage/ml_parquet.go` deklarieren das Schema explizit (`parquet.SchemaOf(barRow{})` / `parquet.SchemaOf(mlRow{})`): auch 0 Zeilen ergeben ein gültiges, lesbares Parquet-Objekt. Katalog, Zielpublikation und Checkpoint werden immer erzeugt, wenn sie fehlen, und sonst nur aktualisiert.
- `transport/http.go` fängt unerwartete Panics sichtbar ab (Log + HTTP 503 `STORAGE_BLOCKED` als JSON), statt die Verbindung abzubrechen.
- `ml-parquet` ist eine datensatzspezifische A6-ML-Projektion (`MLExample` mit `FeatureBars: 1`, `Mode: "bar"`), kein allgemeines Infokarten-Downloadprofil. Die Karte bietet nur `parquet` und `new-csv` an (`app.InfocardProfiles`, `PROFILES`); `outputs.DatasetProfiles`, A6-Export/Curate, `storage.WriteMLParquet` und externe Schnittstellen bleiben unverändert.

**Belege:** `TestWriteBarsParquetEmptyCreatesValidArtifact`, `TestWriteMLParquetEmptyCreatesValidArtifact`, `TestProfileLoadWithEmptyProviderPageCreatesCatalogAndUpdatesOnLaterLoad` (leere Seite erzeugt Publikation, späterer Lauf füllt ohne Duplikat), `TestInfocardProfilesExcludeMLParquetButA6DatasetProfilesStayIntact`, `TestHandlerPanicReturnsVisibleErrorEnvelope`, Dashboard-Test `infocard offers only parquet and new-csv`. `go test ./...`, `go vet ./...`, `npm test` (46/46), `npm run build` grün. Sichtbare Chromium-Abnahme: „Vollständig laden" → `succeeded`, 60 Datensätze im Ziel, `ERRORS: []`, kein Panic im Serverlog.

## Verbleibende Einschränkungen

- Echte Provider-Live-Abnahme bleibt offen: `api.bybit.com` liefert vom aktuellen Egress CloudFront 403 (historisch). Alle obigen Lade- und Bestandsnachweise stammen aus simulierten Anbieter- und echten CAS-/SQLite-/Parquet-/CSV-Tests.
- SOL hat keine verifizierte Emittentenquelle (429); die Karte zeigt nur gesicherte Verzeichnisdaten und benennt die redaktionelle Lücke.
- Bybit V5 dokumentiert die Turnover-Einheit für lineare (Kurswährung) und inverse Verträge (Basiswährung), nicht ausdrücklich für Spot; die UI lässt die Spot-Einheit bewusst offen.
