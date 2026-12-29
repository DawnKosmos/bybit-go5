# Plan: Provider-Adapter für bybit-go5/marketdata vom Top-Branch `dev/data-monster`

Datum: 2026-12-29 · Status: **Umsetzung GO 2026-12-30 — P0/P1 lokal abgeschlossen** (Sync-Fortschritt; siehe Abschnitt 12)
Auftraggeber: Sebastian · Planer: planning-assistant
Repo: `/home/antonm/Projects/bybit-go5` · Modul: `marketdata/`
Basis-Branch: `dev/data-monster` (bei Umsetzungsbeginn festzuschreibender HEAD; `a9672b9` ist der ursprüngliche Prüfstand) · Ziel-Branch (Vorschlag): `dev/provider-adapters`

---

## 1. Intent (STT-normalisiert, unverändert sinngemäß)

- Im Repo `bybit-go5` (STT: „bitly 5“) liegt der Top-Branch `dev/data-monster` („data monster“).
- Im Dashboard ist als Provider aktuell nur `bybit` auswählbar.
- Die bereits recherchierten Provider sollen nun ebenfalls bereitgestellt werden:
  **Adapter liefern, vom aktuellen Top-Branch abzweigen, alles zusammen, immer testen.**
- Benötigen Provider Anmeldung/Key/Kosten: **interne Umsetzung (Konfig-Pfad, Zugangs-Gate, Offline-Tests) trotzdem fertigstellen und weiterarbeiten**; die tatsächlichen externen Beschaffungen (Keys, Konten, Kostenfreigaben) werden **gesammelt in einem Rutsch** erledigt (§8).
- Jetzt ist **nur Planung** beauftragt; keine Umsetzung, kein Enqueue/Nightrun, kein Push/Merge.

---

## 2. Ist-Stand (aus Code/Doku belegt, 2026-12-29)

### 2.1 Bereits recherchierte Provider (Quelle: `docs/round-one/round-one-provider-map.md`)

| Provider | Recherchierter Stand (Doku) | Zugang | Offene Live-Prüfung |
|---|---|---|---|
| Bybit | REST-Kerzen Spot/linear/inverse ab 1m, Instrumente; bereits umfassend adaptiert (A3/B1) | öffentlich | Historie/Marktverfügbarkeit/Region |
| Binance Spot | `GET /api/v3/klines`, `aggTrades`, `depth`, `exchangeInfo`; öffentliche Archive; **ohne API-Key** | öffentlich | Abdeckung/Granularität/Nutzungsbedingungen |
| FRED | Serien-Discovery, Beobachtungen, historische Verstände (Vintages/ALFRED) | **Registrierung + API-Key** | Frequenz/Zeitraum je Serie |
| Hydromancer | 1s-OHLCV für Hyperliquid, partitioniertes Parquet, Fills, Orderbuch-Snapshots | Schlüssel/Kosten/Zugriff **offen** | Abdeckung je Markt/Granularität |
| Dukascopy | Historische Tickdateien über **S3 Requester Pays** | **AWS-Zugang, Abrufkosten möglich** | andere Märkte/Wege/Kosten |

Nicht als Adapter beauftragt (bleiben „ungeprüfte Kandidaten“ laut Provider-Karte): Tiingo, Twelve Data, yfinance, IEX Cloud, Tilla, biquote, LSE Data. Keine Platzhalter als funktionierende Provider ausweisen (Provider-Karte §Korrekturen).

### 2.2 Konkrete Code-Lücken (Belege)

1. **Einzel-Provider-Verdrahtung, hart auf Bybit:**
   - `marketdata/cmd/marketdata/main.go:139` konstruiert `&bybit.Adapter{...}` und setzt `svc.Provider`, `svc.Worker.Fetcher`, `svc.Worker.Discover` fest; Instrument-Seed (Z. 129 ff.) nur `instr_spot_*`.
   - `marketdata/app/service.go:21,24` enthalten je ein `Provider ProviderPort` und `Worker *Worker`; keine Provider-Registry.
   - Hartkodiertes `ProviderID: "bybit"` in `app/fetch_handlers.go:132,266`, `app/export_handlers.go:211`, `app/curate_handlers.go:209`, `app/recipe_handlers.go:235`; Fallback `providerOf()` in `app/worker.go:134-139` liefert `"bybit"`.
2. **Binance-Adapter existiert, ist aber nicht verdrahtet:** `marketdata/providers/binance/` (B2: `FetchKlines`, `FetchAggTrades`, `FetchDepth`, `SpotInstruments`, `FieldCatalog`, `Inventory`, Tests, `live_test.go`); kein Import/Wiring in `cmd/marketdata/main.go`.
3. **Capability-Vertrag und Dashboard passen nicht zusammen:**
   - `09-handoff-contract.md:37` verlangt für `capabilities_list` **Inventarzeilen aus 02** (Status, Beleg, Zugang, Einheit, disabledReason; Filter `providerId?/market?/family?`).
   - `app/service.go:269-291` liefert stattdessen Operationskatalog (`operationId/right/package/implemented/status`).
   - Dashboard `dashboard/src/views/Sources.tsx:12,25` erwartet `CapabilityRow {capabilityId, providerId, status}`; ein `capabilities_list` mit Operationszeilen füllt die Capability-Auswahl nicht korrekt.
   - `transport/contract_test.go:33-35` fixiert die bisherige Operationslisten-Länge (`len(caps.Items) == len(svc.Registry.Order)`) — muss bei Vertragsumstellung angepasst werden.
4. **Dashboard hart auf Bybit:**
   - `dashboard/src/App.tsx:92-94`: Provider-Select enthält nur `<option value="bybit">bybit</option>`.
   - `dashboard/src/api.ts:51-52`: `defaultSelection.providerId = 'bybit'`, `capabilityId = 'bybit.spot.bars.pt1m'`.
5. **Pipeline ist Bars-only:** Worker `FetchPage → PublishBarsPage` (`app/worker.go:172-184`, `storage/publish_page.go`); Schema (`storage/store.go:110-114`) nur `instruments`/`bar_objects`. Trades/Quotes/Book/Funding/OI/Streams sind in B1/B2 **Adapter-Fähigkeiten**, nicht an Fetch-Pipeline/Export angebunden. Domain kennt Intervalle ab `PT1M` (`domain/time.go`), `PT1S`/Tick/Makro-Reihen haben (noch) kein Pipeline-Format. Provider-Austauschbarkeit ist über Capability ID/Inventory vorgesehen (02: „Capability = stabile ID für Provider, Zugang, Markt, Familie, Preisart und Auflösung“).
6. **Kein Zugangs-/Konfigurationsmodell pro Provider** vorhanden (nur `MARKETDATA_*` in `cmd/main.go`); keine Capability-Statusfälle `access_required`/`blockiert` sichtbar.

---

## 3. Scope

### In Scope (ein Branch, ein Gesamtlauf)
1. Branch `dev/provider-adapters` seriell vom Top-Branch `dev/data-monster` am in P0 festgeschriebenen HEAD (Serial-Top-Regel, kein Fan-Out von `main`).
2. **Provider-Plattform** in `marketdata/app` + Wiring in `cmd/marketdata`:
   - Provider-/Capability-Registry (Adapter melden Deskriptoren an; UI/Service kennen keine konkreten Provider).
   - `capabilities_list` gemäß 09-Vertrag als Inventarzeilen (providerId, capabilityId, Familie, Markt, Transport, Status, Zugang, Einheit, liveStatus, evidenceId, disabledReason; Filter `providerId/market/family`).
   - Provider-/Capability-gebundene Auflösung für `instruments_list`, `fields_list`, `discovery_refresh`, `availability_probe`, `fetch_plan`, `fetch_start`, Worker-Fetcher, `jobs_list(providerId)` — **kein hartkodiertes „bybit“ mehr**.
   - Serien-/Instrumentenbindung an `provider_id` + `capability_id` (Registrierung bei Discovery; Series IDs bleiben opaque IDs).
   - Zugangs-/Konfigurationsmodell: Credentials ausschließlich aus Umgebungsvariablen; fehlender Key ⇒ `accessStatus: access_required` mit `disabledReason`, kein Netzwerkversuch, kein App-Absturz.
3. **Dashboard-Anpassung:** Provider-Auswahl und Capability-Auswahl kommen aus `capabilities_list`; Providerwechsel filtert Capabilities und setzt Auswahl zurück; nicht verfügbare Capabilities zeigen Grund; Default-Auswahl nicht mehr hart `bybit`; `dist` neu bauen.
4. **Adapter für alle vier recherchierten Provider zusätzlich zu Bybit:**
   - **Binance Spot:** bestehenden Adapter vollständig verdrahten (Bars Ende-zu-Ende; Trades/Book wie B2 als Adapter-Capabilities mit Inventarzeilen sichtbar).
   - **FRED:** neues Paket `marketdata/providers/fred/` — Serien-Discovery/Suche, Beobachtungen inkl. Vintage-Fenster (realtime_start/end), Key-Gate; Fixtures + Vertragstests; Capability-Zeilen.
   - **Hydromancer:** neues Paket `marketdata/providers/hydromancer/` — dokumentierte Hyperliquid-Fähigkeiten (1s-OHLCV/Parquet, Fills, Orderbuch-Snapshots) gemäß Primärdoku-Prüfung; Zugangs-Gate; Fixtures + Tests.
   - **Dukascopy:** neues Paket `marketdata/providers/dukascopy/` — FX-Tickdaten über S3 Requester Pays gemäß Primärdoku-Prüfung; Zugangs-/Kosten-Gate; Fixtures + Tests.
   - Jeder Adapter: eigenes `MAINTENANCE.md`, eigene `inventory.go` (Status getrennt: Implementierung, Laufzeitzugang, Pipeline-Nutzung und Live-Nachweis), keine Cross-Imports zwischen Provider-Paketen (01/06 B2).
5. **Tests nach jeder Phase** („immer testen“): Offline-Tests für alles Neue, `go test ./...` grün, Frontend-Build grün, `git status` sauber; Live-Proben nur opt-in mit vorhandenen Credentials (§7).
6. Dokumentation: Provider-Karte/Inventarstand aktualisieren, neue Erkenntnisse (Primärquellen, Endpoints, Limits, Zugangswege) je Adapter in `MAINTENANCE.md` + `inventory.go`.

### Out of Scope (bewusst)
- Push, Merge, PR, Veröffentlichung (Sebastian).
- Live-Netzabrufe ohne ausdrücklich gesetzte Live-Flags/Credentials; keine Registrierung/Käufe/Kostenfreigaben (→ §8 externe Liste).
- Kompletter Neuentwurf der Fetch-/Export-Pipeline für Nicht-Bar-Familien (Trades/Book/Ticks/Makro) — siehe §7.4; keine erfundene Umdeutung von Ticks/Makro in OHLCV-Bars.
- Ungeprüfte Kandidaten als Adapter (Tiingo, Twelve Data, etc.).
- Umbau der heruntergeladenen Infokarte (Plan `docs/round-two/download-infokarte-plan.md`) — nicht Teil dieses Auftrags.
- Neue Architektur- oder Provider-Prioritäten ohne primäre Doku-Prüfung.

---

## 4. Zielarchitektur / konkrete Änderungen

### 4.1 Provider-Plattform (Backend, `marketdata/app/...`)

- **Capability-Deskriptor** (app-neutral, von Adaptern geliefert):
  `capabilityId`, `providerId`, `family` (bars|trades|book|quotes|macro|ticks|funding|open-interest…), `market`, `transport`, `raster`/`interval` (soweit zutreffend), `unit`, `access` (`public`|`api_key`|`requester_pays`…), `authEnvNames` (nur Namen, keine Werte), `status` (`implemented`/`offline-bedient`/`dokumentiert-offen`/`blocked`), `accessStatus`, `pipelineEnabled`, `liveStatus` (`NOT_RUN`|`PASS`), `evidenceId`, `documentPath`, `documentStand`, `notes`, `disabledReason`.
- **Registry-Schnittstelle im `app` (Consumer-Port):** Registrierung/Lookup per Capability/Provider; liefert Capability-Liste mit Filtern; liefert Instruments/FieldCatalog je Capability; liefert Fetcher je Provider/Capability. Keine universelle Provider-Klasse mit leeren Methoden (01): getrennte Familien-Ports (z. B. bestehender `JobFetcher` für Bars; optionale Familien-Ports lediglich additiv, soweit in diesem Lauf verdrahtet).
- **Verdrahtung in `cmd/marketdata/main.go`:** alle Adapter konstruieren, in Registry einhängen; `svc.Provider`/`Worker.Fetcher`/`Worker.Discover` durch Registry-Zugriff ersetzen; Instrument-Seed/Discovery providerneutral.
- **Auflösungspfad:**
  1. UI wählt `providerId` + `capabilityId` + Instrument/`seriesId`.
  2. `instruments_list{capabilityId}` → Registry löst Provider/Capability → Adapter (oder gefangener Fixture-/Cache-Pfad); jede Zeile trägt provider-/capability-gebundene `seriesId` (additiv; Fallback auf `instrumentId` für Bestandskompatibilität).
  3. `fetch_plan` bindet Serie → Provider/Capability in Plan/SeriesPlan; `fetch_start` setzt `Job.ProviderID`/Capability aus dem Plan (nicht mehr Literal `"bybit"`); Worker holt Fetcher aus Registry und nutzt den bestehenden per-Provider-Semaphor.
  4. Export/Curate/Recipe/Jobs übernehmen Provider/Capability aus Plan/Serie statt Literal.
- **`capabilities_list`** liefert den 09-Inventarvertrag (ersetzt Operationsliste; Testanpassung siehe §2.2/§7). Operationskatalog bleibt intern für Dispatch/Rechteprüfung erhalten.
- **Kein Netz beim Start:** Adapter integrieren nur Konfiguration (Env); Capability-Zeilen werden statisch/aus Inventar erzeugt. Fehlender Key ⇒ `access_required` + `disabledReason: "env FRED_API_KEY fehlt"` (oder analog).
- **Secret-Hygiene:** Keys nur per Env zur Laufzeit; niemals in Job-Payload, Audit, Logs, Fehlertexte oder Capture-Metadaten; URL/Fehlermeldungen redigieren (FRED-Key ist Query-Parameter!). Test dafür pro Adapter.

### 4.2 Adapter je Provider (Ziel-Capabilities, alle mit Offline-Vertragstests)

Namen/Endpoints werden in Phase 0/1 zuerst gegen die **offizielle Primärdoku** geprüft und in `inventory.go`/`MAINTENANCE.md` belegt; Abweichungen zur bisherigen Recherche werden dokumentiert, nicht erfunden.

| Provider | Paket | Capabilities (Ziel) | Transport/Zugang | Pipeline-Nutzung im Lauf |
|---|---|---|---|---|
| Bybit | `providers/bybit` (bestehend) | unverändert (`bybit.spot.bars.pt1m`, B1-Familien) | REST/WS, öffentlich | verdrahtet über neue Registry |
| Binance Spot | `providers/binance` (bestehend) | `binance.spot.bars.pt1m`, `binance.spot.trades.recent`, `binance.spot.book.snapshot` | REST, öffentlich/ohne Key | **Bars verdrahtet** (Instrumente, Plan, Fetch, Coverage); Trades/Book als Adapter-Capability sichtbar |
| FRED | `providers/fred` (neu) | `fred.series.search`, `fred.series.metadata`, `fred.series.observations` (inkl. Vintage/Release-Fenster) | HTTPS REST, **API-Key** (`FRED_API_KEY`) | Adapter + Capability-Inventar + Tests; keine Bar-Pipeline (Familie `macro`) |
| Hydromancer | `providers/hydromancer` (neu) | nach Primärdoku z. B. `hydromancer.hyperliquid.bars.pt1s`, `hydromancer.hyperliquid.fills`, `hydromancer.hyperliquid.book.snapshot` | HTTPS/Parquet-Download, **Schlüssel/Kosten offen** | Adapter + Inventar + Tests; Zugangs-Gate |
| Dukascopy | `providers/dukascopy` (neu) | `dukascopy.fx.ticks` (gemäß geprüfter Doku; ggf. weitere belegte Familien) | S3 Requester Pays (SigV4), **AWS-Credentials/Kosten** | Adapter + Inventar + Tests; Kosten-/Zugangs-Gate |

Adapter-Regeln (einheitlich):
- Half-open `[start,end)` in Provider-Grenzen übersetzen (end−1ms etc.), Fixture mit Randzeilen.
- Exakte Dezimalstrings (nie Binärfloat), Presence getrennt (fehlend/null/0), Duplikat-/Konfliktregeln, stabile Sortierung.
- Fehlerklassifikation wie bestehend (`429`/`Retry-After` = retryable, `5xx` = PROVIDER_DOWN, `401/403` = Zugang blockiert/nicht retrybar, Timeout, Parser-/Schemafehler = terminal mit Rohbeleg erhalten).
- Capture-Grenze + Rohantwortbeleg (kein typisierter Decode vor Capture) wie Bybit/Binance.
- Unbekannte Herkunfts-/Listing-Daten bleiben „unbekannt“ (nie raten).
- Status: Neue Live-Erfolge erst nach tatsächlich durchgeführter, belegter Live-Probe auf `PASS` setzen; sonst `NOT_RUN` und sichtbar.

### 4.3 Dashboard (Frontend)

- `capabilities_list` laden; Providerliste aus den Zeilen ableiten; Provider-Select dynamisch (`bybit`, `binance`, `fred`, `hydromancer`, `dukascopy`, sofern geliefert).
- Bei Providerwechsel: `capabilityId` auf erste verfügbare Capability dieses Providers setzen (sonst leer + Grund), `seriesId`/`snapshotId` leeren (bestehende Parent-Invalidierung).
- Capability-Select zeigt `capabilityId · status` und `disabledReason`; nicht verfügbare Capability nicht startfähig, Grund sichtbar.
- `defaultSelection` ohne festes Provider-/Capability-Literal (Frontend wählt nach §4.5 aus dem Inventar; gültige Deep-Links bleiben erhalten).
- Quellen-/Abdeckungsansichten nutzen die Reihe aus Provider+Capability+Instrument unverändert weiter; Fehler sichtbar (kein stiller Zustand).
- `npm run build` neu, `dist` eingebettet aktualisieren; Typecheck.

### 4.4 Konfiguration / Zugangsmodell

- Env-Variablen (Namen in Doku/Inventar, nur Werte extern):
  - `FRED_API_KEY` (Pflicht für FRED-Capabilities)
  - `HYDROMANCER_API_KEY` (bzw. nach Doku finaler Name) + optionale `HYDROMANCER_BASE_URL`
  - `DUKASCOPY_*` + Standard-AWS-Credentials aus der Laufzeitumgebung für S3 Requester Pays (exakter Mechanismus nach Doku-Check)
  - Live-Flags: `BYBIT_LIVE=1`, `BINANCE_LIVE=1`, `FRED_LIVE=1`, `HYDROMANCER_LIVE=1`, `DUKASCOPY_LIVE=1` (nur mit Credentials; Tests überspringen sonst).
- `MARKETDATA_PROVIDERS` (optional): explizite Aktivierungsliste; Default = alle registrierten Adapter (public sofort nutzbar, key-/kostenpflichtige als `access_required` sichtbar, passiv).
- Kein Start-Netzaufruf; alle Live-Proben getrennt opt-in.

---

### 4.5 Verbindliche Routing-, Kompatibilitäts- und Abnahmeregeln

- **Inventar und Ausführbarkeit.** Erhalte den 09-Vertrag einschließlich Paging und stabiler Sortierung nach `providerId, capabilityId` (Filter vor Paging). `status` beschreibt die Umsetzung, `accessStatus` den Laufzeitzugang (`ready`, `access_required`, `blocked`), `liveStatus` den belegten Live-Stand. `pipelineEnabled` ist nur bei vollständig verdrahtetem Bybit-/Binance-Bars-Pfad wahr. Fetch/Probe verlangen zusätzlich einen ausführbaren Zugang und die für die Operation registrierte Capability. Adapter-only-Einträge bleiben mit eigenem Grund sichtbar, auch bei gesetzten Credentials. UI und Backend verwenden dieselben Freigabekriterien. Die bestehende Dispatch- und Rechteprüfung bleibt vorgeschaltet.
- **Discovery und IDs.** Nutze die bestehenden 09-Eingaben weiter: Discovery ist providergebunden, Instrument- und Feldlisten sind capability- und versionsgebunden. `instrumentId` und `seriesId` bleiben unterschiedliche Bezeichner. Erhalte bestehende IDs, Listing-Epochen, Snapshots, Coverage und Objektpfade. Ergänze die Bindung im vorhandenen Katalog per wiederholbarer, atomarer Migration. Backfill nur aus eindeutigem Bestandskontext; für nachweislich alte Bybit-Bestände gilt die bisherige Bybit-Capability. Der Altdaten-Fallback bleibt auf diesen Bestand begrenzt. Neue Discovery-Daten müssen auch bei identischem Börsensymbol je Provider und Capability getrennte, stabile Serien liefern. Unbekannte, mehrdeutige oder versionsfremde Zuordnung vor Access/Netz/Jobanlage mit fachlichem Fehler abbrechen.
- **Fetch und Wiederanlauf.** Ein Fetch-Plan darf mehrere Serien derselben Capability umfassen. Gemischte Provider oder Capabilities werden vor Planpersistenz als `INVALID_INPUT` abgewiesen. Provider-/Capability-Bindung und Discovery-Version gehören in den gespeicherten Plan und dessen Hash. `fetch_start` routet aus dem verifizierten Plan; der Worker prüft die gespeicherte Bindung und den aktuellen Zugang vor Remote-I/O oder Veröffentlichung. Discovery-Jobs beziehen den Provider aus der Anfrage, Probe-Jobs Capability und Symbol aus dem versionierten Instrument. Alte nichtterminale Jobs nur anhand ihrer eindeutigen Altbindung ausführen; sonst mit Grund terminieren, ohne Netzwerk oder Publikation. Historische Jobs bleiben lesbar. Seitenlimits und Fenster pro Capability aus dem Adaptervertrag übernehmen; Folgeabrufe müssen Fortschritt machen und bestehende Budget-/Retry-Grenzen respektieren.
- **Abgeleitete Jobs.** Export, Curate und Recipe beziehen Herkunft aus den referenzierten Serien/Snapshots; vorhandene Multi-Input-Operationen bleiben möglich. Haben alle Quellen denselben Provider, erhält der Job dessen ID. Bei gemischter Herkunft bleibt die skalare Job-Provider-ID leer und die Einzelherkunft im bestehenden Lineage-/Quellbezug erhalten. Der bestehende skalare Filter `jobs_list(providerId)` filtert nach Job-Provider-ID.
- **Frontend-Zustand.** Der Client liest alle relevanten Inventarseiten. Beim Einstieg gewinnt ein gültiger Deep-Link; ohne solchen Link wählt der Client die erste ausführbare Bars-Capability in Inventarreihenfolge. Beim Providerwechsel nur in dessen Capabilities suchen, Serie/Snapshot und bestehende abgeleitete Auswahl zurücksetzen. Gibt es keine ausführbare Capability, bleiben Inventar und Gründe sichtbar und Fetch-Aktionen gesperrt. Abfragen und Cache-Schlüssel an die aktive Provider-/Capability-/Versionsauswahl binden.
- **Quellen- und Kostengates.** P0 hält je Capability Quelle, API-/Formatstand, Zugangsweg, Zeitsemantik und bekannte Limits fest. Ist der Vertrag belegt, wird der Adapter auch ohne Zugang mit Offline-Fixtures fertiggestellt. Fehlt ein implementierbarer Vertrag, dokumentiere exakt die fehlende Information und registriere einen sichtbaren `blocked`-Eintrag ohne aktiven Client; unabhängige Phasen laufen weiter. Für kostenpflichtige Abrufe sind Credentials und gesondertes Kosten-Opt-in plus begrenztes Abrufbudget erforderlich. `*_LIVE=1` allein genügt nicht. Konfiguration, Discovery und Offline-Tests dürfen keine kostenpflichtige Anfrage auslösen.
- **Regressionstests.** Mit alter Katalog-Fixture Upgrade zweimal ausführen und unveränderte Bybit-IDs, Coverage, Objekte und Job-Historie nachweisen. Identische Symbole bei Bybit/Binance auf Isolation prüfen. Gemischten Fetch-Plan, falsche Discovery-Version, fehlenden Zugang, Adapter-only-Fetch und nicht auflösbaren Altjob jeweils vor Remote-I/O abweisen. Beide Bars-Pfade offline von Discovery/Instrument über Plan, Job und Worker bis Coverage/Export abnehmen; auch HTTP/MCP-Filter und Paging prüfen.

## 5. Umsetzungsphasen mit Gates

| Phase | Inhalt | Gate (muss grün/belegt sein) |
|---|---|---|
| **P0** | Branch `dev/provider-adapters` von dem in P0 festgeschriebenen HEAD von `dev/data-monster`; Baseline `cd marketdata && go test ./...`; `cd marketdata/dashboard && npm run build`; Doku-Preflight: Primärquellen für FRED, Hydromancer, Dukascopy prüfen (Endpoints, Auth, Limits, Zeit/Format, Kosten) und Erkenntnisse in Plan-nachführung/`MAINTENANCE.md` festhalten | Basis-SHA protokolliert; sauberer Checkout, Go- und Dashboard-Baseline grün; Quellenentscheidung pro Capability dokumentiert. Bei roter Baseline den betroffenen Pfad anhalten, Fehler und Reproduktion melden und keine fachfremde Reparatur einbauen. |
| **P1** | Provider-Plattform Backend (Registry, Capability-Deskriptoren, Routing, `capabilities_list`-Vertrag, ProviderID/Capability-Bindung, Env-/Access-Gate, Secret-Redaction); Bybit + Binance (Bars Ende-zu-Ende) registrieren; alte `bybit`-Literale entfernen; Tests anpassen/ergänzen | `go test ./...` grün; neue Tests: Registry/Filter, Routing zu Binance (kein Bybit-Aufruf), `capabilities_list` HTTP/MCP-Parität, `ProviderID` im Job, Access-Gate ohne Netz, Redaction |
| **P2** | Dashboard dynamisch (Provider/Capability/disabledReason/Default), `dist` neu bauen | `npm run build` grün; Go-Dashboard-Tests grün; manueller/automatisierter Nachweis: Providerliste enthält mehrere Provider |
| **P3** | Binance-Verdrahtung im laufenden Dienst verifizieren + Inventory-Zeilen (bars, trades, book; B2-Live-Beleg nur für die nachgewiesenen Capabilities und den geprüften Adapterstand übernehmen) | Offline-E2E: Auswahl `binance` → Instrument → Plan → Fetch → Coverage grün mit Fixture; keine Bybit-Anfrage |
| **P4** | FRED-Adapter (`providers/fred`): Discovery/Metadata/Observations/Vintages, Fixtures, Key-Gate, Fehler-/Redaction-Tests, Inventory, `MAINTENANCE.md`, Doku-Update Provider-Karte | `go test ./... -run Fred`/gesamte Suite grün; ohne Key keine HTTP-Anfrage; mit Fixture Key-Pfad getestet |
| **P5** | Hydromancer-Adapter (`providers/hydromancer`): Doku-Check, Datenwege (Parquet/HTTP) gemäß Doku, Fixtures/Tests, Key-/Kosten-Gate, Inventory, `MAINTENANCE.md` | Gesamte Suite grün; belegter Vertrag: ohne erforderlichen Zugang keine Anfrage und `access_required`; Parser-Fixtures deterministisch. Fehlender Vertrag: `blocked` mit konkret fehlender Spezifikation und ohne aktiven Client. |
| **P6** | Dukascopy-Adapter (`providers/dukascopy`): Doku-Check (S3 Requester Pays, Dateiformat/Kompression, Symbole/Zeitzonen), Fixtures/Tests, Credentials-/Kosten-Gate, Inventory, `MAINTENANCE.md`; ggf. neue LZMA-Dependency nur nach Dependency-Gate (Lizenz/Offline/Plattform) | Gesamte Suite grün; belegter Vertrag: ohne Credentials `access_required`; Kostenpfad niemals automatisch. Fehlender Vertrag: `blocked` mit konkret fehlender Spezifikation und ohne aktiven Client. |
| **P7** | Abschluss: Doku (Provider-Karte + Bericht, `MAINTENANCE.md` je Adapter), kompletter Testlauf, Frontend-Build, `git status --porcelain` leer; Commits lokal (conventional, je Provider/Plattform); keine Testartefakte | Alle anwendbaren Gates und Regressionstests aus §4.5 grün; Abschlussbericht mit Evidenz, separat ausgewiesenen Vertragsblockern und offenen Live-Proben; §8-Liste als nächstes Go |

---

## 6. Akzeptanzkriterien (messbar)

- Provider-Select im Dashboard zeigt **alle registrierten Provider** aus `capabilities_list` (mind. `bybit`, `binance`, `fred`, `hydromancer`, `dukascopy` bei vollständigem Lauf), nicht hartkodiert.
- Providerwechsel setzt Capability-/Instrumentauswahl konsistent zurück; nicht verfügbare Capabilities sind mit Grund als nicht ausführbar sichtbar.
- `capabilities_list` liefert 09-konforme Inventarzeilen mit Status/Access/disabledReason und filtert nach `providerId`/`market`/`family`; HTTP und MCP liefern dasselbe fachliche Ergebnis.
- Binance-Bars laufen offline Ende-zu-Ende über die Registry: `instruments_list` (capability `binance.spot.bars.pt1m`) → `fetch_plan` → `fetch_start` → Job `providerId=binance` → Worker nutzt Binance-Fetcher → Coverage/Objekte; kein Bybit-Aufruf, kein hardcodiertes `"bybit"`.
- Kein Provider-Paket importiert ein anderes Provider-Paket; Adapter sind einzeln aus der Registry nehmbar (Bybit bleibt funktionsfähig).
- FRED und alle anhand eines belegten Datenvertrags implementierbaren Hydromancer-/Dukascopy-Capabilities: Offline-Fixtures decken Mapping, Grenzen, Duplikate/Fehlende, Fehlerklassifikation (inkl. 401/403/429/5xx/Malformed), Capture und Wiederholung ab; ohne Konfiguration erfolgt **kein** Netzaufruf und bei bekanntem, fehlendem Zugang ist der Zugangsstatus `access_required` mit benanntem Env-Namen. Fehlt der Datenvertrag selbst, gilt §4.5.
- Secrets (API-Key in URL/Query, Tokens, AWS-Credentials) erscheinen in keiner Ausgabe, keinem Log, Job-Payload, Audit oder Fehlertext; Test dafür vorhanden.
- `cd marketdata && go test ./...` komplett grün offline; `cd marketdata/dashboard && npm run build` grün; `git status --porcelain` leer nach Testlauf.
- Änderungen liegen als lokale Commits auf dem neuen Branch; kein Push/Merge.
- Provider-Doku (`round-one-provider-map.md` bzw. Folgebericht) und `MAINTENANCE.md` je Provider aktualisiert; Live-Status nur für tatsächlich durchgeführte Proben `PASS`.

---

## 7. Entscheidungen mit empfohlenem Standard (GO = Übernahme; Widerspruch = anderer Standard)

1. **Branch:** `dev/provider-adapters` von `dev/data-monster` am in P0 festgeschriebenen HEAD, seriell; alle Phasen auf diesem Branch; keine Zwischen-Branches nötig.
2. **Capability-Wahrheit:** Adapter deklarieren Capability-Deskriptoren; Service/UI beziehen aus Registry; `capabilities_list` wird 09-konform auf Inventarzeilen umgestellt (Operationsliste bleibt intern; Tests werden angepasst). Grund: bestehender Vertrag + Dashboard-Erwartung; kein Zweitsystem.
3. **Serienbindung:** Serien-/Instrumentenregister erhält `provider_id` + `capability_id`; `instruments_list` liefert capability-gebundene `seriesId` (additives Feld, Fallback `instrumentId` für Altdaten). Keine Ableitung von Semantik aus ID-Strings; IDs bleiben opak.
4. **Adapter-Capabilities außerhalb der Bar-Pipeline:** In diesem Lauf werden Adapter + Capability-Inventar + Vertragstests für alle dokumentierten Familien geliefert (Muster B1/B2); die Fetch-/Parquet-Pipeline bleibt vorerst Bars-only. Für Binance-Bars wird die Registry-Verdrahtung vollständig Ende-zu-Ende geliefert. Keine Umdeutung von FRED-Beobachtungen oder Dukascopy-Ticks in Bars. Pipeline-Anbindung weiterer Familien ist ein eigener, danach zu entscheidender Auftrag.
5. **Zugänge:** Credentials ausschließlich Env; fehlend ⇒ sichtbar `access_required`; Implementierung und Offline-Tests laufen ohne Keys vollständig durch. Externe Beschaffung gesammelt nach Abschluss (§8).
6. **Dukascopy-Kompression (falls Doku LZMA/bi5 bestätigt):** geprüfte, reine Go-Library (z. B. `github.com/ulikunitz/xz`, Lizenz/Offline/Plattform im Dependency-Gate prüfen) statt Shell-Aufruf/cgo; nur wenn Primärdoku das Format bestätigt.
7. **Kein Provider-/Netzaufruf beim Start;** Live-Proben nur per `*_LIVE=1` plus Credentials; Live-Status erst nach belegter Probe `PASS`.
8. **`MARKETDATA_PROVIDERS`:** optional; Default alle Adapter registriert (public nutzbar, key-/kostenpflichtige sichtbar `access_required`). Kein silently-disabled Provider.

---

## 8. Externe Erledigungen (gesammelt, ein Rutsch — nicht Teil der Umsetzung)

1. **FRED:** kostenlosen API-Key registrieren (fred.stlouisfed.org) → `FRED_API_KEY` setzen; danach `FRED_LIVE=1`-Probe (Series Search, Observations, Vintages).
2. **Hydromancer:** Zugangsweg/Kosten laut Primärdoku klären, ggf. Account/Key beschaffen und Kostenfreigabe erteilen; Env setzen; Live-Probe.
3. **Dukascopy:** AWS-Zugang für S3 Requester Pays einrichten, Requester-Pays-Kostenfreigabe/Budget festlegen; Zielmärkte bestätigen; Live-Probe nur nach Kostenfreigabe.
4. **Region/Netz:** Zugangsbeschränkungen für Bybit/Binance aus dem Zielnetz prüfen (Live-Proben).
5. **Optional:** Entscheidung zu späterer Pipeline-Anbindung von Trades/Book/Ticks/Makro-Familien (nicht blockierend für Adapter-Lieferung).

---

## 9. Risiken / Stolpersteine

- **FRED-Key im Query-String:** muss aus Fehlermeldungen/URLs/Captures redigiert werden; sonst Secret-Leak in Logs/Audit/Jobs.
- **Dukascopy Requester Pays:** jeder Abruf kann Kosten erzeugen → niemals automatisch, harte Gates/Budget, nur explizite Live-Probe.
- **Hydromancer-Doku unklar:** Zugriffsmodell/Abdeckung sind laut Provider-Karte offen; in P0 zuerst primäre Doku prüfen; wenn Zugang ohne Freigabe nicht möglich, bleibt Capability `access_required`/`blocked` mit Grund — kein Fake-Provider.
- **Pipeline-Grenze:** Nur Bars sind derzeit speicher-/exportfähig; Nicht-Bar-Familien dürfen nicht als „fertig ladbar“ dargestellt werden; Status unterscheidet `offline-bedient` (Adapter) und Pipeline-Nutzung; Dashboard disabledReason.
- **Testvertrag `capabilities_list`:** bestehende Tests (`transport/contract_test.go`, ggf. Acceptance) prüfen Operationslisten-Länge → bei Umstellung mitziehen; HTTP/MCP-Parität wahren.
- **Hartkodierte Provider-Literale** können leicht zurückkehren; Regressionstest (Fetch mit Binance-Serie darf keinen Bybit-Fetcher aufrufen) + Review.
- **300-Zeilen-Limit** (coding-best-practice): Registry, Handlers und Adapter sauber modularisieren statt große Dateien zu lassen.
- **Unbekannte Listing-/Zeitangaben** nie raten; non-bar-Zeitachsen (Event/Publication/Receipt) dort sichtbar trennen, wo belegt; Unbekanntes als unbekannt.
- **Kein `PT1S`/Tick-Format im Kern:** Hydromancer 1s/Dukascopy-Ticks bleiben Adapter-Domänentypen; eine spätere Pipeline-Erweiterung darf nicht stillschweigend als bereits erledigt gelten.

---

## 10. Dokumentation / Commits / Rückgabe

- Doku-Updates: `docs/round-one/round-one-provider-map.md` (Stand/Belege/Live-Status), neuer Abschlussbericht unter `docs/round-two/` (Provider-Adapter-Lieferung, Gate-Ergebnisse, offene Live-Proben), `marketdata/providers/<id>/MAINTENANCE.md`.
- Commits lokal auf `dev/provider-adapters` (z. B. `feat(marketdata): provider registry and capability contract`, `feat(marketdata): wire binance provider …`, `feat(marketdata): add fred adapter`, `feat(marketdata): add hydromancer adapter`, `feat(marketdata): add dukascopy adapter`, `test/docs`); Conventional Commits; kein Push/Merge.
- Abschlussmeldung an Sebastian: Ergebnis, geänderte Dateien/Branch, Testbelege (go test + npm build + git status), offene Live-Proben, §8-Liste, nächste Entscheidung (GO für Live-Proben/Keys).

---

## 11. Nächster Schritt

Sebastian prüft diesen Plan (insbesondere §7 Entscheidungen, §3 Scope) und erteilt GO zur Umsetzung. Danach wird `dev/provider-adapters` von `dev/data-monster` abgezweigt und P0–P7 in einem Lauf mit den Gates aus §5/§6 umgesetzt.

---

## 12. Fortschritt 2026-12-30 (P0/P1 lokal)

- **P0 Basis:** `dev/provider-adapters` von `dev/data-monster` @ `ebca5eb` (Fixplan §§1–4 abgeschlossen, Bybit-403-Meldung behoben). Baseline `go test ./...`, Dashboard-Build und 28 Frontend-Tests grün.
- **P0 Quellen-Check (blockiert, nicht erfunden):** Die Primärquellenprüfung für FRED, Hydromancer und Dukascopy über `researcher` scheiterte an dessen Free-Nutzungslimit; direkter Webzugang des Maintainers ist je Overlay nicht gestattet. Deshalb werden in P4–P6 **nur belegbare** Verträge implementiert; nicht verifizierbare Endpunkte/Pfade werden als sichtbarer `blocked`-Eintrag ohne aktiven Client ausgewiesen (§4.5) — kein erfundenes API-Schema.
- **P1 umgesetzt (lokal, grün):** `app.ProviderRegistry` + `CapabilityDescriptor`/`InventoryRow`, `capabilities_list` im Registry-Modus (HTTP/MCP-Paritätstest), Access-Gate (`access_required` mit Env-Namen, kein Netz), Provider-/Capability-Bindung an `InstrumentInfo` + additive DB-Migration (`instruments.provider_id/capability_id`), Planner-/Fetch-/Worker-Routing aus Plan-Bindung statt `"bybit"`-Literal, `FetcherFor`/`DiscoverFor` je Provider, Bybit- und Binance-Adapter über `app.ProviderAdapter` registriert, `MARKETDATA_PROVIDERS`-Filter, Secret-Redaction-Test. `go test ./...` grün; alle berührten Dateien ≤300 Zeilen.
- **Nächster Schritt:** P2 Dashboard dynamisch aus `capabilities_list`, dann P3 Binance-E2E offline, P4–P6 mit markierten Vertragsblockern.

---

## 13. Abschlussstand 2026-12-30 (P0–P7 + Binance.US)

Branch `dev/provider-adapters`, seriell von `dev/data-monster` @ `ebca5eb`.
Lokale Commits: `04f9140` (P0/P1), `9980454` (P2), `6a89855` (P3),
`a24f504` (P4 FRED), `600f0df` (Binance.US), `14da038` (P5 Hydromancer
blocked), `5511330` (P6 Dukascopy blocked), Abschluss-Commit P7 Doku.

| Provider | Registry-ID | Umsetzung | Zugang | Pipeline | Live |
|---|---|---|---|---|---|
| Bybit | `bybit` | bestehend, Registry-gebunden | public | Bars | B1-Belege |
| Binance Spot | `binance` | B2 verdrahtet | public | Bars E2E | B2-PASS |
| Binance.US | `binance.us` | parametrisierte zweite Instanz (kein Copy-Paste, kein Cross-Import) | public | Bars E2E isoliert | `NOT_RUN` (Parität nicht verifiziert) |
| FRED | `fred` | `providers/fred`, 3 Capabilities | `FRED_API_KEY` (`access_required`) | Adapter-only (`macro`) | `NOT_RUN` |
| Hydromancer | `hydromancer` | `blocked`, kein aktiver Client | `blocked` (Vertrag offen) | nein | `NOT_RUN` |
| Dukascopy | `dukascopy` | `blocked`, kein aktiver Client / keine Kostenanfrage | `blocked` (Vertrag/Kosten offen) | nein | `NOT_RUN` |

- **Vertragsblocker (§4.5, nicht erfunden):** Die Primärquellenprüfung
  über `researcher` blieb in dieser Sitzung blockiert (`Free usage limit
  reached` / Web-Suchwerkzeuge nicht verfügbar). FRED ist auf die lokal
  belegten round-one-Primärquellen und Offline-Fixtures gestützt; die
  exakte Schema-/Limit-Prüfung bleibt offen. Hydromancer und Dukascopy
  sind mit konkret benannten fehlenden Vertragsdetails als `blocked`
  sichtbar, ohne aktiven Client.
- **Dashboard:** Provider-/Capability-Auswahl kommt ausschließlich aus
  `capabilities_list`; alle sechs Provider erscheinen, `binance.us` mit
  eigener Bars-Capability, `fred` mit `access_required`, Hydromancer/
  Dukascopy mit `blocked` und Grund. Kein `bybit`-Default im Frontend.
- **Bybit-Region (belegter Befund):** `api.bybit.com` liefert aus dem
  US-VPN-Exit (`ipinfo.io/country=US`) HTTP 403 mit CloudFront-Geo-Block;
  `statusFailure` zeigt Status + Body statt decode-Fehler. Keine Umgehung,
  keine Positivliste ohne Primärquellenprüfung (siehe Abschlussbericht).
