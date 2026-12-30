# Plan-Lücken-Audit · Was im Live-Testplan fehlt

Datum: 2026-12-30 · Geprüft gegen: `docs/steuerung/2026-12-30-dashboard-live-testplan.md` (Plan), `…-dashboard-live-ergebnisse.md` (Ist-Lauf), `…-live-testplan-mcp-und-browser.md`, `docs/round-two/mcp-dashboard-steuerung-testplan-2026-12-30.md` (Stufen 0–6) und Code-Inventar (`marketdata/app/operations.go`: 41 Ops; `marketdata/dashboard/src/App.tsx`: 9 Ansichten).
Befund: Der Browserlauf war ehrlich, aber der **Plan selbst** hat Lücken, die direkt zu den `NOT_RUN`-Stellen geführt haben. Nach Schwere sortiert; jede Lücke nennt Plan-Stelle → Ist → Korrekturvorschlag.

## Kritisch (Plan-Loch hat einen Test unmöglich gemacht)

| ID | Lücke | Beleg |
|---|---|---|
| **L1** | **Kein Mechanismus für einen laufenden Job.** Plan P4/D3 verlangt Pause/Resume/Cancel, definiert aber kein langsames Fixture (Verzögerung/großer Bereich). Folge: Jobs enden in Sekunden, `job_pause/resume/cancel` auf laufendem Job = `NOT_RUN`. | Ergebnisse „D3-jobs TEILWEISE/NOT_RUN“. Korrektur: Fixture-Modus mit künstlicher Seitendauer als eigener Datensatz `D3b-langlauf` vorsehen. |
| **L2** | **Snapshot-Übergabe zwischen Ansichten nicht geplant.** P6/P7/P8 setzen „bestätigter Bestand aus D3“ voraus, aber kein Schritt übergibt die `snapshotId` in die Auswahl (`sel.snapshotId`: `Chart.tsx:17–19` verlangt sie, `Analysis.tsx:118` deaktiviert ohne sie). Die Trennregel „eigene Daten je Stufe“ braucht ausdrücklich eine benannte ID-Übergabe. | Direktursache von B3/B4 (`snapshot not found:`, deaktivierte Vorschau). |
| **L3** | **Fetch-Modi nicht als Stufendaten geführt.** `fetch_plan.mode` = `history\|backfill\|live\|revalidate` (`operations.go`); UI bietet nur history/backfill/live (`Coverage.tsx:50–52`, live = „separat freizugeben“), `revalidate` (mit Pflicht-`reason`) fehlt in der UI. Kein Plan enumeriert die Modi; auch das Pflicht-`budget`-Objekt (kein selbst gesetztes LIMIT, `keine-selbstgesetzten-budgets.md`) wurde in der Netzwerkliste nie auf den von der UI gesendeten Wert geprüft. | Ergebnisse zeigen nur Default-Modus; Budget-Wert unbelegt. |

## Wichtig (Prominente Planzusagen wurden still fallengelassen)

| ID | Lücke | Beleg |
|---|---|---|
| **L4** | **W05 „2 Monate laden“ geschrumpft.** Sebastian-Wunsch W05 (30.12. 17:00) verlangt ~2 Monate; der Live-Lauf fuhr 2 Tage / 64 Datensätze. Mehrseitiges Laden (Paging über 200-Minuten-Seiten) ist damit live **nie** erreicht worden — im Ergebnis nicht als `NOT_RUN` ausgewiesen. Die dashboard-live-Pläne streichen Stufe 6 kommentarlos, statt W05 als vertagt zu führen. | Ergebnisse D2/D3. |
| **L5** | **Persistenz/Restart/Crash aus dem Plan gefallen.** Round-two-Stufe 4 (Restart, Crash nach 2/3 Seiten → `failed·interrupted`, Resume holt nur Rest, Download nach Reload bytegleich) existiert im Dashboard-Live-Plan nicht; P1–P10 sind nur Vorwärtsfahrt. | Kein Restart-Schritt in Plan oder Lauf. |
| **L6** | **Negativ/Security-Matrix auf eine Zeile geschrumpft.** Round-two-Stufe 5 (Actor je Right/`FORBIDDEN`, CSRF fehlt/falsch, Extra-JSON, Übergröße, Wildcard-Bindung beim Start, Provider-403/Timeout/429) wurde in D7 zu einer Zeile; das Ergebnis meldet „D7 PASS“ auf Basis von Clipping + `blocked` + `INVALID_INPUT`. CSRF-negativ ist per normaler UI-Klicks gar nicht auslösbar (Token wird von der Seite gesetzt) — der Plan definiert kein Injektionsverfahren; ein Read-only-Actor war nicht konfiguriert. | Plan Z.17 vs. Ergebnisse D7. |
| **L7** | **Positiver Löschpfad komplett undefiniert.** `delete_confirm` ist bewusst nicht in der UI; MCP-Fahrt A10 plant nur „ohne Bestätigung verhindert“. Nirgends steht: Wegwerf-Artefakt erzeugen → Preview → Confirm mit `approvalId` (wer stellt sie aus? Right `delete`) → `audit_list`-Beleg → Artefakt weg. B5 (erfundene ID akzeptiert) fiel nur zufällig auf, weil der Plan keinen sauberen Negativfall (existierende vs. fehlende ID) vorgab. | `live-testplan` A10, Ergebnisse B5. |

## Mittel (Tiefe/Evidenz lückenhaft)

| ID | Lücke | Beleg |
|---|---|---|
| **L8** | **Nur ein Provider hat Daten geladen.** `profile_load` lief nur über binance-Fixture (BTCUSDT). Bybit/binance-us: nur `instruments_list`; Feldwechsel (Turnover-Default → anderes Feld) und Instrumentsuche (Plan P2) ohne Evidenz im Ergebnis. Plan D1 stoppt beim Umschalten. | Ergebnisse D1/D2. |
| **L9** | **12-vs-13-Widerspruch bei `NICHT_IN_UI`.** Code-Inventar: **12** Ops fehlen im Dashboard-Src (`catalog_list, lineage_get, discovery_refresh, availability_probe, sample_get, export_preview, delete_confirm, audit_list, maintenance_report, recipe_get, recipe_run, recipe_result_get`); `artifact_download` existiert als Code (`infocard/exportflow.ts`), ist aber ungebunden → funktional die 13. Die Pläne sagen pauschal „13 MCP-only“, ohne die Diskrepanz zu benennen. | Round-two §2.1/§4 vs. Src-Grep 30.12. |
| **L10** | **Eigenes Belegformat nicht eingehalten.** Plan §2 verlangt Screenshot 1400 px **und** 800 px je Phase; real: 800 px nur P1/P10, mehrere Ansichten nur einfach (`view-*.png`). Zusätzlich Phasen-Drift: Ergebniszeile „D4-analyse“ ist mit „P6“ überschrieben, obwohl Plan-P6 = Bestand, P7 = Analyse — B2 wird dadurch der falschen Phase zugeordnet. Inspektor (Plan P1) ohne eigenes Ergebnis. | Plan §2 Z.36 vs. `shots/`-Bestand. |
| **L11** | **CI/Race-Doku veraltet.** Round-two W14-Zeile behauptet, eine CI-Datei sei „nicht nachgewiesen“ — `.github/workflows/ci.yml` existiert seit `98d631d` (29.12.) mit getrennten Root-/Marketdata-Jobs (build/vet/test/**race**, Timeouts, Generator-Repro, keine Credentials). Fehlt im Plan: Nachweis, dass die CI für diesen Branch tatsächlich grün lief (GitHub-Lauf als Evidenz, nicht nur Datei-Anwesenheit). | `git log -- .github/workflows/ci.yml`. |
| **L12** | **Keine Befund→Fix→Regressionstest-Kette.** B1–B5 sind präzise dokumentiert, aber kein Plan definiert je Befund: deterministischen Test (z. B. `storage_get`-Form-Contract für B2, Existenzprüfung für B5, Feld-Allowlist für B4) + Browser-Wiederholungslauf mit Abnahmekriterium. Ohne das droht „Fix ohne Beweis“ nach Coding-Best-Practice/TDD-Regel. | Ergebnisse „Echte Befunde“ ohne Folgeplan. |

## Klein (Vertragslücken für den kommenden MCP-Server)

| ID | Lücke | Beleg |
|---|---|---|
| **L13** | **GO-1-MCP-Vertrag unterspezifiziert.** `live-testplan` §2 nennt stdio + 41 Tools aus `operationCatalog()`, aber nicht: Werkzeugbenennung, Fehlerabbildung (MCP-Protokollfehler vs. `CallResult`-Envelope), Actor/Rechte-Injektion (inkl. Read-only-Fall), `initialize`-Handshaking/Version, Timeout-/Cancel-Verhalten bei langen Jobs. Transport-Widerspruch: MCP-Plan sagt stdio, `localhost-only-vorgabe.md` erlaubt stdio **oder** Loopback — zu vereinheitlichen (Sebastian baut, Maintainer prüft nur). | §2 Z.32–36 vs. Localhost-Vorgabe. |

## Stärkste Punkte (keine Lücke)

- Localhost-only ist jetzt kanonisch festgeschrieben und code-seitig fail-closed (`validateLoopbackAddr` + Test) — hier fehlt kein Plan.
- D0–D7-Trennung und Fixture-Isolation verhinderten externen Providerverkehr; ehrliche `NOT_RUN`-Ausweisung statt Schein-PASS.
- Abgrenzung „MCP-Server baut Sebastian“ ist in allen Plänen konsistent.

## Vorgeschlagene Plan-Ergänzung (nächster GO-Umfang)

1. **D3b-langlauf** (L1): Fixture mit Seitendauer; Pause→Resume (nur Restseiten) und Cancel auf laufendem Job im Browser belegen.
2. **Snapshot-Handoff-Schritt** (L2): Nach D3 explizit `snapshotId` aus `profile_stock_get`/`snapshots_list` in die Auswahl übernehmen, dann P6/P7/P8 — vorher bleibt D5 ehrlich `NICHT AUSLÖSBAR`.
3. **Modi-Matrix** (L3): je Modus ein Datensatz (history/backfill), `live` nur mit eigenem GO, `revalidate` als `NICHT_IN_UI` oder UI-Lücke; Budget-Wert der UI aus der Netzwerkliste belegen.
4. **W05 ehrlich machen** (L4): 2-Monate-Range im Fixture (Paging sichtbar) **oder** als vertagt mit `NOT_RUN` im Ergebnis führen — nicht still auf 2 Tage schrumpfen.
5. **Stufe 4+5 wieder aufnehmen** (L5/L6): Restart/Crash/Resume-Lauf + Negativmatrix (zweite Actor-Konfig, CSRF-Injektion per Direktaufruf, Wildcard-Start muss fail-closed scheitern) als eigene Datensätze.
6. **Lösch-Positivpfad über MCP** definieren (L7), sobald Sebastians MCP-Server steht.
7. **Je Befund B1–B5** einen deterministischen Regressionstest + Browser-Wiederholung als Abnahme (L12); 12/13-Zählung korrigieren (L9), CI-Lauf-Beleg einfordern (L11), MCP-Vertragspunkte mit Sebastian klären (L13).
