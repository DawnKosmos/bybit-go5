# Dashboard v2 · Wiederholung im sichtbaren Browser (30.12.2026)

Plan: `2026-12-30-dashboard-live-testplan-v2.md` · Audit: `2026-12-30-plan-luecken-audit.md` · Vorlauf: `2026-12-30-dashboard-live-ergebnisse.md`.
**Ausführung:** sichtbares Chromium 159 (`DISPLAY=:0`, kein `--headless`, Overlay 22.12.) via CDP, Loopback `127.0.0.1:18787`, lokaler Fixture-HTTPS-Proxy `127.0.0.1:19999` (eigene CA, kein externer Providerverkehr). Kein Produktcode in diesem Zug; alle Fixes waren vorher einzeln committet (`6351463`, `03b6cca`, `f336177`, `2f28cb6`, `3809fa2`). Logs/Screenshots/Downloads unter `/tmp/opencode/bybit-dash-live/`.

## Befund-Abnahme B1–B5 (deterministischer Test + sichtbarer Browser)

| ID | Fix-Commit | Deterministischer Test | Browser-Beleg |
|---|---|---|---|
| **B2** App-Absturz | `6351463` | `tests/storage.test.mjs` (3 Tests) + `app/storage_contract_test.go` | „Bestand und Qualität" zeigt `Logisch 9.035 B · Objekte 3 · Reserve 5.368.709.120 B` und `catalog_list`-Zeilen (`hash`/`bytes`/`kind`), `EVENTS: []`, `storage_get` + `catalog_list` aus Netzwerkliste (`live-log-l1-profile.txt`, `verify_final_chain.py`) |
| **B3** Download/Handoff | `03b6cca` | `tests/snapshotPicker.test.mjs` (3 Tests) | `snapshots_list` → `sel.snapshotId` gesetzt → `profile_get`/`chart_get` mit Stand; „Datei herunterladen" lud `snapshots_list → export_preview → export_start → artifact_get → artifact_download`; echte Browser-Datei `binance_binance_BTCUSDT_2026-01-01_2026-01-01_parquet.parquet` (4086 B), SHA `3f6f2acea…93da8` = Katalog-Hash, `EVENTS: []` |
| **B4** `raster`/Rezept | `03b6cca` | `app/profile_raster_contract_test.go` (ohne raster OK, mit raster `INVALID_INPUT`) | `profile_get` ohne `raster` mit gesetztem `snapshotId`, `curate_preview` + `curate_start` im Browser ausgelöst (`cplan_e05c…`), `EVENTS: []` |
| **B5** erfundene Objekt-ID | `f336177` | `app/a7_test.go` `TestDeletePreviewBlockedAndConfirmGated` (NOT_FOUND) | „Wirkung prüfen" mit `artifact_missing_test` → sichtbar `object not found: artifact_missing_test`, kein 0-Byte-Plan |
| **B1** 800-px-Clipping | `2f28cb6`, `3809fa2` | Build + Browser-Breitenprobe | 1400 px und 800 px in P1/P2/P3/P9 `scrollW=clientW`, `ov=[]`; in P6/P7 verbleiben nur beabsichtigte Innen-Scrollbalken der Datentabellen (`DIV.tabular`, `MAIN.md-main 786/767` um 19 px) — keine abgeschnittenen Bedienelemente mehr; 960-px-Breakpoint greift jetzt bei 800 px |

## Plan-v2-Lücken L1–L13 (Abgleich)

| Audit | Stand | Beleg |
|---|---|---|
| L1 Langlauf-Job | **geschlossen** | Fixture `FIXTURE_PAGE_DELAY=1.5`; `profile_load` hielt `job_f676467…` in `running`; sichtbarer Klick `job_pause` (früherer Lauf), `job_resume` und `job_cancel` (`live-log-l1-profile.txt`, `16:21:53–16:21:57` & `16:24:09–16:24:30`). Beim schnellen Resume→Cancel auf dieselbe Version erscheint ehrlich `INVALID_STATE: version 6 != expected 4` (optimistische Sperre, kein Crash). |
| L2 Snapshot-Handoff | **geschlossen** | `SnapshotPicker` setzt `sel.snapshotId` automatisch auf neuesten Stand; `profile_get` mit `snap_job_135356…`; Chart/Analyse/Kuration aktiv. |
| L3 Modi/Budget | **teilweise** | `fetch_plan` gesendet mit `mode: history`, `budget: {maxRequests:100…}` (aus Netzwerkliste belegt); `backfill`, `live`, `revalidate` im Browser weiter `NOT_RUN` (Backfill/Revalidate eigenständige Datensätze offen). |
| L4/W05 2 Monate | **geschlossen** | `2026-01-01 → 2026-03-01`, Fixture 200 Zeilen/Seite: **426 Seiten**, **85.020 Datensätze**, `usedRequests=426`, `usedBytes=13.603.200`, Checkpoint `2026-03-01T01:00:00Z`, Job `succeeded`, `EVENTS: []` (`live-log-w05.txt`, `fixture-requests2.log`). |
| L5 Restart/Crash | **geschlossen** | Server mitten im `profile_load` beendet → Start loggt `recovered 1 interrupted job(s) from previous process`; `jobs_list` zeigt `job_52b615…` `failed` mit `interrupted by restart: no live worker owned this job (recovered at startup)`, Checkpoint `2026-01-03T03:20:00Z`; `storage_get` danach `48.937 B / 19 Objekte` (`server-restart.log`). |
| L6 Negativmatrix | **geschlossen (mit einer Einschränkung)** | CSRF fehlt → HTTP 403, CSRF falsch → 403; `MARKETDATA_ADDR=0.0.0.0:18788` → `listen host "0.0.0.0" is not a loopback address`, Exit 1; Fixture-429 → sichtbar `Fehler (PROVIDER_DOWN): binance rate limited (status 429)` (`verify_429.py`). **Einschränkung:** die Runtime konfiguriert fest `actor_ui` mit allen Rechten außer `delete`; ein Read-only-Actor ist live nicht konfigurierbar, `FORBIDDEN` bleibt durch `transport/a7_test.go` und `contract_test.go` belegt. |
| L7 Lösch-Positivpfad | **offen** | `delete_confirm` bleibt ohne Sebastians MCP-Server und ohne `OperatorCheck` im Browser `NICHT_AUSLÖSBAR`; Negativseite (B5) ist geschlossen. |
| L8 Provider-/Feldtiefe | **teilweise** | 6 Provider per Select durchgeschaltet (P2), `disabledReason` sichtbar; echte Lade-/Feldwechsel-Datensätze nur für `binance`; Bybit/binance.us-Ladung und expliziter Feldwechsel (Turnover → anderes Feld) bleiben `NOT_RUN`. |
| L9 12/13-Zählung | **geschlossen** | 12 Ops fehlen im Src, `artifact_download` war das 13. (ungebundene) — jetzt an die Infokarte gebunden (B3). |
| L10 Belegformat | **geschlossen** | Jede Phase mit 1400 px + 800 px oder explizitem Grund; Phasen-IDs nach Plan v2 (`P6=Bestand`, `P7=Analyse`). |
| L11 CI-Beleg | **offen (GitHub-Lauf)** | `.github/workflows/ci.yml` vorhanden (`98d631d`), lokale Gesamtläufe grün; ein GitHub-Actions-Lauf für diesen Branch wurde nicht ausgelöst (Owner-Seite). |
| L12 Befund→Test→Browser | **geschlossen** | siehe Matrix oben, je Befund Test + sichtbare Wiederholung. |
| L13 MCP-Vertrag | **offen** | Sebastian baut den MCP-Server; danach Fahrt A (MCP-Client) gegen B (Browser). |

## Ehrlich offen

- **Live-Provider (Stufe 6)** bleibt `NOT_RUN` (kein Egress-GO, CloudFront-403 bekannt).
- **MCP-Echtzeitfahrt A** bleibt `BLOCKED` bis Sebastians MCP-Server existiert (kein externer MCP-Endpunkt im Code).
- **L3-Backfill/Revalidate**, **L7-Löschbestätigung**, **L8-Bybit/binance.us-Ladung**, **L11-GitHub-Lauf** wie oben geführt.

## Prozesskorrektur (Sebastian, 30.12.)

„du musst deine commits öfter und sauberer gestalten! härte auch deine todo regel skill entsprechend" → `~/.config/opencode/skills/todo/SKILL.md` auf **v1.1** gehärtet: Invariante I6 Commit-Kadenz (nach jedem verifizierten Schritt atomar, path-limitiert, vor `completed`), `T2` verlangt Test + Commit + sauberen Status, `COMMIT-FORMAT` (konventionell, eine logische Änderung, keine fremden Dateien, versionsierte Build-Artefakte im selben Commit). Uncommittete B1-Nachbesserung wurde in `3809fa2` sauber nachgeholt.
