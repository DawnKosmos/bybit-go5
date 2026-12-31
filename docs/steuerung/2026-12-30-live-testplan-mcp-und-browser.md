# Live-Testplan · MVP-Soll, MCP-Echtzeit-Steuerung und Dashboard-Browser

Datum: 2026-12-30 · Branch `dev/provider-adapters` @ `7fa8413` · Status: **Plan, GO offen**
Korrigiert nach Sebastians Rückmeldung: **nicht** Code-Tests, sondern **ich bediene die Suite selbst zur Laufzeit** — einmal über einen echten MCP-Client, einmal über den Webbrowser im Dashboard. Zuerst steht fest, was der **MVP** nach den vorhandenen Plänen und seinen Ansagen können soll; die MCP-Werkzeuge werden davon abgeleitet, nicht erfunden.

## 1 · Soll-Katalog des MVP (aus Plänen + Sebastian-Ansagen)

Quellen: `docs/round-one/round-one-acceptance.md`, `round-one-mcp.md`, `round-one-dashboard.md`; `docs/round-two/01..09`, `download-infokarte-plan.md`, `infokarte-profilbestand-und-laden.md`, `infokarte-profilbestand-abnahme-2026-12-30.md`, `provider-adapters-abnahme-2026-12-30.md`, `keine-selbstgesetzten-budgets.md`, `docs/adapter/bybit-go5-provider-adapters-2026-12-29.md`; Wunschregister W01–W16 (`docs/round-two/mcp-dashboard-steuerung-testplan-2026-12-30.md`); Audit-Katalog (29.12.).

| # | MVP-Fähigkeit (Soll) | Beleg aus Plänen / Ansagen | Ist-Stand vorausschauend |
|---|---|---|---|
| M01 | **Ein Kern, zwei Zugänge:** Dashboard und MCP auf demselben Dispatch, gleiche Optionen, gleicher Datenstand, gleiche Jobübersicht, gleiche Fehler | `round-one-acceptance.md:11`, `round-one-mcp.md:7`, `03-operationen.md:3` | Dispatch/HTTP-Parität ja; **externer MCP-Server fehlt** |
| M02 | **Discovery & Auswahlkette:** Provider → Capability → Instrument → Felder → Zeitraum/Intervall; aus Discovery entnommene IDs, keine freien Namen | `round-one-mcp.md:9–15`, W02 | 41 Ops + dynamische Providerwahl im Header/Quellen |
| M03 | **Abdeckung/Lücken sichtbar:** vorhandene/fehlende Bereiche, `0` vs `""` vs fehlende Spalte vs `unavailable`, Grün/Rot-Balken | `download-infokarte-plan.md:2`, `infokarte-profilbestand-abnahme`, W04 | `profile_stock_get`, `coverage_get`, Infokarte-Balken |
| M04 | **Laden in den Katalog (Provider → Datenmonster):** Plan → Start → seitenweise Publikation + Checkpoint → **kein selbst gesetztes Budget** → Fortsetzung aus Katalog nach Abbruch | `keine-selbstgesetzten-budgets.md`, W05, `03-operationen.md` | umgesetzt, offline belegt; Live `NOT_RUN` |
| M05 | **Datei herunterladen (Datenmonster → Browser-Datei):** zwei klar getrennte Aktionen („Fehlende Daten laden" / „Datei herunterladen"), Snapshot pinnt „gleiche Anfrage = gleiche Datei" | `download-infokarte-plan.md:2,6`, W01/W03 | `artifact_download`; Infokarte hat aktuell „Fehlende laden"/„Vollständig laden", kein direkter Datei-Download-Button in der Karte (Abweichung!) |
| M06 | **Qualität/Analyse/Chart/Indikator:** begrenzte Aggregate, Stichprobe, Chart + SMA(20) mit Warm-up-Maske, identische Werte in beiden Zugängen | `round-one-acceptance.md:7`, `03-operationen.md`, W09 | Implementiert, UI/Dispatch geprüft |
| M07 | **Kuration & Dataset-Export:** Vorschau (PlanHash, Differenz, Qualitätsentscheid) → Start → versioniertes Artefakt, Rezept v1 | `round-one-mcp.md:16–17`, `09-handoff-contract.md:63` | Implementiert; `export_preview`/`recipe_run` nicht im UI |
| M08 | **Katalog, Herkunft, Speicher:** Stände, Eltern/Kinder, Bytes, Schutz, Storage-Karte | `round-one-mcp.md:20`, `03-operationen.md` | Implementiert; `catalog_list`/`lineage_get` nicht im UI |
| M09 | **Verwaltung/Löschschutz:** Löschvorschau zeigt Abhängigkeiten; Bestätigung nur mit Getrennt-Identität/`approvalId`, atomare Auditspur | `round-one-acceptance.md:21`, `09-handoff-contract.md:25`, Audit-Punkt 06 | Vorschau in UI, `delete_confirm` im Dispatch; echte Betreiber-Identität offen |
| M10 | **Wartung & Diagnose:** Fehlerursache sichtbar (`PROVIDER_DOWN`/403, `STORAGE_BLOCKED`), Meldung mit Evidence-IDs | `round-one-mcp.md:22`, W12, Audit-Punkt 04 | `maintenance_get` in UI, `maintenance_report`/`audit_list` nicht in UI |
| M11 | **Provider-Vielfalt & Zugangsgates:** mehrere Provider im Dashboard, fehlender Key → `access_required` ohne Netz, fehlender Vertrag → sichtbar `blocked`, keine Keys im Repo | W11/W13, Provider-Plan §4/§6 | bybit/binance/binance-us nutzbar; fred `access_required`; hydromancer/dukascopy `blocked` |
| M12 | **Härtung:** Loopback-only, zufälliges CSRF, Race-feste Jobs, Request-Validierung, sichtbare Fehler, CI ohne Credentials | Audit-Katalog (P0–P2) + W14 | bis auf CI-Nachweis umgesetzt |
| M13 | **Gestalt/Bedienung:** Provider oben, Start/Ende eigene Zeilen, Kalender ohne Plus/Minus, volle Fensterbreite ohne Zerlegung, Jobliste zeigt Daten | W06/W07/W08, `download-infokarte-plan.md:5` | Kalender/Provider ja; **800-px-Clipping belegt**; Jobliste-Inhalt noch nicht live geprüft |

**Soll-MCP aus M01–M13 abgeleitet:** 41 Operationen (Identität `operationId` aus `app.operationCatalog()`), `tools/list` dynamisch aus derselben Registry, `tools/call` über `CallChecked`, identische Fehlercodes/Hashes wie HTTP, keine second source of truth. **Live-Server ist die Voraussetzung — heute fehlt er.**

## 2 · Vorstufe GO-1: MCP-Echtzeit-Endpunkt herstellen

Ohne echten MCP-Server ist „via MCP in Echtzeit testen" nicht ausführbar (Stufe 0 = `BLOCKED`). Vor dem Live-Lauf ist darum genau dieses Stück zu bauen (aus `plan-restriktionen-aufheben.md` R1/R3, unverändert):

1. `marketdata/cmd/marketdata-mcp`: stdio-JSON-RPC-MCP-Server, startet auf denselben `app.Service` + Fixture-/Loopback-Datenstand; `tools/list` erzeugt 41 Tools aus `operationCatalog()` (Name, `inputSchema`, Rechte-Hinweis), Antwort = bestehende `CallResult`-Form.
2. Actor/Rechte aus Env/Config ohne Secrets; `CallChecked` bleibt vor jeder Ausführung; kein Netz beim Start.
3. Live-Client-Treiber im Testlauf: `initialize` → `tools/list` → `tools/call` je Operation gegen den laufenden Server-Prozess (nicht In-Process-Import), antwortvergleich mit `POST /api/v1/{op}`.

Gate: `tools/list` = 41, Parität 41/41, kein stiller Free-/Netzaufruf. Danach erst die Echtzeit-Fahrten.

## 3 · Echtzeit-Fahrplan A — Ich steuere alles via MCP-Client

Laufender Server + echter MCP-Client (stdio), **Reihenfolge ist die Nutzungskette**, nicht Paketreihenfolge. Pro Schritt notiere ich: Aufruf, Antwort-IDs/Hashes, beobachteter Zustand im laufenden Dienst, Fehlercode bei Negativfall.

| Schritt | MCP-Aufrufe (in Echtzeit) | Beobachtungsziel |
|---|---|---|
| A1 | `capabilities_list` (filter Provider/Family/Market) | mehrere Provider, `accessStatus`/`disabledReason` sichtbar; `fred` = `access_required`, `hydromancer`/`dukascopy` = `blocked` |
| A2 | `instruments_list` → `fields_list` → `discovery_refresh` → `availability_probe` | gültige IDs aus Discovery, Felder/Einheiten, Probe ohne unerlaubten Netzaufruf |
| A3 | `coverage_get` → `fetch_plan` → `fetch_start` (mit frischem `idempotencyKey`) | Plan/Hash, Job `queued→running→succeeded`, seitenweise Publikation, **kein LIMIT aus selbst gesetztem Budget** |
| A4 | `jobs_list`, `job_get`, `job_pause`, `job_resume`, `job_cancel` | Job im selben Zustand wie im Dashboard, Pause/Resume/Cancel sichtbar quittiert |
| A5 | `profile_stock_get`, `profile_load` (`missing`, `full`) | Balken/Belegung stimmen mit Katalog, Nachladen ohne Duplikate, Doppelstart gesperrt, **0 vs "" vs missing_column vs unavailable** |
| A6 | `quality_get`, `profile_get`, `compare_get`, `sample_get`, `chart_get`, `indicator_get` | Aggregationen/Masken/Warm-up identisch zu Dashboard |
| A7 | `curate_preview` → `curate_start`, `export_preview` → `export_start`, `artifact_get`, `artifact_download`, `snapshots_list` | Datei/Artefakt-Hash stabil bei gleicher Anfrage; Download liefert echte Bytes |
| A8 | `catalog_list`, `lineage_get`, `storage_get` | Stände, Herkunft, Bytes, Schutz sichtbar |
| A9 | `recipe_preview` → `recipe_save` → `recipe_get` → `recipe_run` → `recipe_result_get` | versioniertes Rezept, Ergebnisreferenz |
| A10 | `delete_preview` (negativ: ohne Bestätigung), `maintenance_get`, `audit_list`, `maintenance_report` | Löschung ohne `approvalId` verhindert; Audit zeigt vorherige Mutationen |
| A11 | Negativ-Matrix live: falsches Recht, ungültige Params, Extra-JSON, Übergröße, unbekannte Op, Provider-403/Timeout | fachlicher Fehlercode, kein Crash, keine halbe Mutation |

**Gegenprobe:** Ein über MCP gestarteter Job erscheint im Dashboard (Stufe B), und umgekehrt — das ist der eigentliche Beweis für M01.

## 4 · Echtzeit-Fahrplan B — Ich bediene dasselbe im Webbrowser

Server auf Loopback, **echter Browser** (Chromium headless mit CDP-Steuerung: Klicks, Selects, Eingaben, Screenshots, Netzwerkliste) — kein HTML-lesen, kein `curl`-Ersatz. Pro Ansicht eigene Screenshots (1400 px **und** 800 px) + Netzwerk-Operation + DOM-Zustand.

| Ansicht | Echtzeit-Handlung im Browser | Abgleich mit A / Erwartung |
|---|---|---|
| Quellen und Märkte (M11/M02/M13) | Provider wechseln (bybit/binance/binance-us/fred/hydromancer/dukascopy), Capability/Instrument wählen, Suche, Liste öffnen | dynamische Liste, `disabledReason` sichtbar, kein Clipping bei 800 px (Befund von heute prüfen) |
| Infokarte (M03/M04/M05/W02) | Instrument-Knopf öffnet Karte, Zeitraum Kalender (Jahr/Monat/Tag, **keine +/- Spinner**), Feldauswahl, „Fehlende Daten laden"/„Vollständig laden", Fortschritt, Bestandsbalken grün nach Laden; Datei-Download prüfen | `profile_stock_get`/`profile_load` live; grün = Beleg; **Abweichung M05 dokumentieren** (kein eigener Datei-Download-Button in der Karte) |
| Abdeckung und Abruf (M02/M04) | Auswahl + Plan + Start, Lücken vor/nach | identische Job-ID/PlanHash wie A3; kein selbst gesetztes LIMIT |
| Jobs (M06/W06) | Liste öffnen, Daten des vom MCP gestarteten Jobs ansehen, Pause/Resume/Cancel | A4-Auftrag sichtbar; Jobliste zeigt Inhalt, nicht nur ID |
| Bestand und Qualität (M03/M08) | Bestand/Qualität nach dem Laden | gleiche Zahlen wie `quality_get`/`storage_get` aus A6/A8 |
| Analyse und Metadaten / Chart (M06) | Analyse laufen lassen, Chart + SMA(20) | gleiche Maske wie A6, Warm-up ohne falsche Null |
| Kuration und Dataset (M05/M07) | Vorschau → Start → **Download-Button klicken** | `export_preview`/`export_start`/`artifact_download` echt ausgelöst; Browser-Datei ankommen sehen |
| Verwaltung / Wartung (M09/M10) | Löschvorschau, `maintenance_get`; prüfen, was fehlt | `delete_confirm`/`audit_list`/`maintenance_report` als `NICHT_IN_UI` vermerkt, nicht erfunden |

Befundformat je Schritt: `Zeit · Ansicht/Operation · Klick-/Aufrufkette · Antwort/ID/Hash · Screenshot-Pfad · PASS/FAIL/ABWEICHUNG`.

## 5 · Reihenfolge und GO-Gate

1. **GO-1 (Code-Änderung):** R1/R3 MCP-Server + Client-Treiber bauen; danach `go test ./...`, `go vet`, `npm test`, `npm run build` grün, lokaler Commit. Ohne GO-1 bleibt A (`BLOCKED`).
2. **A (MCP-Echtzeit)** und **B (Browser-Echtzeit)** fahren; B-Startansicht/Befund 800 px ist schon da, aber erst mit A+B vollständig belastbar.
3. **Abweichungen statt Reparatur im selben Zug:** M05-Download-Button in der Infokarte, 800-px-Clipping und die 13 UI-losen Ops werden als konkrete Abweichungen eingetragen; Änderungen daran brauchen ein eigenes GO (oder werden aus R4/R6 des Aufhebungsplans beauftragt).
4. **Live-Provider (S6)** bleibt `NOT_RUN`, bis Egress + dein GO vorliegen; Fixture-/Loopback-Betrieb ist für A+B ausreichend und wird als solcher ausgewiesen.

**Kurz gesagt:** Der Plan legt zuerst fest, was der MVP können muss, macht dann den echten MCP-Zugang verfügbar und fährt anschließend **beide Zugänge im laufenden System mit echten Klicks und echten Tool-Calls** — nicht mehr bloß `go test`.

Sag **GO**, dann starte ich mit GO-1 und fahre A und B vollständig durch.
