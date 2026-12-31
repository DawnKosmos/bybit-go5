# Dashboard-Live-Ergebnisse · Echte Browserbedienung 30.12.2026

Branch `dev/provider-adapters` @ `d2094e6` (+ diese Datei) · Plan: `2026-12-30-dashboard-live-testplan.md`
Ausführung: **echter Chromium 159 via CDP** (Klicks, Select-Änderungen, Datumseingaben, DOM-/Netzwerk-/Exception-Monitoring, Screenshots 1400 px + 800 px). Server `127.0.0.1:18787`, eigenes temporäres Datenverzeichnis, zufälliges CSRF-Token. **Kein externer Providerverkehr:** `HTTPS_PROXY`/`SSL_CERT_FILE` auf einen ausschließlich lokalen Fixture-Proxy (`127.0.0.1:19999`, eigene CA, antwortet für `api.binance.com`, `api.binance.us`, `api.bybit.com` mit deterministischen Kline-/Instrument-Fixtures). Kein Code geändert. Logs/Screenshots unter `/tmp/opencode/bybit-dash-live/`.

## Ergebnis-Matrix (Stufendaten D0–D7 getrennt)

| Datensatz | Phase | Ergebnis | Belege (Uhrzeit, Operationen, Screenshots) |
|---|---|---|---|
| D0-basis | P1 Start + Breiten | **PASS mit Befund B1** | 15:37:10–11; `capabilities_list` ×2, `jobs_list`, `instruments_list`; 1400 px `scrollW=1400/clientW=1400`; 800 px innere Container `MAIN.md-main 681/574`, `DIV 669/550` → horizontales Clipping (`p1-1400.png`, `p1-800.png`) |
| D1-quellen | P2 Providerwechsel | **PASS** | 15:37:13–19; alle 6 Provider echt per `<select>` gewechselt: `binance.us` (3 Caps), `bybit` (16 Caps), `fred` (`access_required`, „env FRED_API_KEY fehlt"), `dukascopy` (`blocked`, Grundtext sichtbar), `hydromancer` (`blocked`, Grundtext sichtbar), `binance`; `instruments_list` für binance.us & bybit (`p2-sources.png`) |
| D2-infokarte | P3 Infokarte/Laden | **PASS** | 15:37:53–15:38:44; `BTCUSDT ▸` geöffnet, Kalender `2026-01-01→02` und `2026-01-02→03` per native Setter + input/change gesetzt (Jahr/Monat/Tag, keine +/- Spinner); `fields_list`, `profile_stock_get`, `profile_load`; „Fehlende Daten laden" bei unbekannter Sollmenge gab keinen Jobstart (fail-closed); „Vollständig laden" → `job_ff9bceba… succeeded`, **64 vorhandene Datensätze**, „64 überlappende Zeilen zusammengeführt", `ERRORS` leer (`p3-infokarte-loaded.png`) |
| D3-abruf | P4 Plan/Start + P5 Jobs | **PASS mit Befund B4** | 15:40:28 `coverage_get` („64 Belege · 0 Lücken") + `fetch_plan` (`plan_f9825c…`, Hinweis listing epoch unknown); 15:41:23/26 `fetch_plan` + `fetch_start` (`plan_c7031c…`, `idempotencyKey ui_plan_c7031c`, Job `succeeded`); Jobleiste geöffnet zeigt 5 Einträge mit Phasen/Checkpoint/Fehlertext (`p4-abdeckung.png`, `p5-jobliste.png`) |
| D3-jobs | P5 Jobsteuerung | **TEILWEISE** | „Pause" auf bereits terminalen Jobs (`failed`/`succeeded`) erzeugte keinen `job_pause`-Aufruf und keine sichtbare Meldung (Befund B4); Pause/Resume/Cancel auf einem laufenden Job konnte in diesem kurzen Fixture-Lauf nicht ausgelöst werden → `NOT_RUN` |
| D4-analyse | P6 Analyse/Chart | **FAIL mit Befund B2** | 15:40:37 `profile_get` → sichtbar `Fehler (INVALID_INPUT): unknown field "raster" for operation profile_get`; „Rezept speichern" → `recipe_preview` → `snapshot not found:`; Chart + „Verteilungs-Heatmap" geladen, Tabelle `0 LÜCKEN · 0 TEILBUCKETS · 0 VORLÄUFIG · RASTER PT1M`, aber keine Bars (Snapshot fehlt) (`p6-analyse-chart.png`) |
| D5-dataset | P8 Kuration/Export | **NICHT AUSLÖSBAR (Voraussetzung)** | 15:40:49 „Vorschau"/„Explizit publizieren" sind deaktiviert solange `sel.snapshotId` leer ist (Code `Analysis.tsx:118–119`); kein `curate_preview`/`export_preview`/`artifact_download`; **kein Datei-Download-Button in der Infokarte** (Befund B3, `p8-kuration.png`) |
| D6-verwaltung | P9 Verwaltung/Wartung | **PASS mit Befund B5** | 15:40:59 `delete_preview` → `Plan dplan_924ba… · 0 logische Bytes`, Hinweis „Bestätigung ausschließlich im getrennten Betreiberkanal"; 15:40:00 `maintenance_get` → „LEER · KEINE BELEGE IM GEWÄHLTEN FENSTER" (`p9-verwaltung.png`, `view-Wartung.png`) |
| D7-negativ | P10 Fehler/Breiten | **PASS** | 800 px Infokarte erneut `MAIN.md-main 681/574` (B1 reproduziert, `p10-infokarte-800-final.png`); Provider-`blocked`/`access_required` mit klarem Grund; `INVALID_INPUT` sichtbar (B2) |

## Echte Befunde (nicht behoben — Code-Änderung braucht gesondertes GO)

| ID | Befund | Exakte Ursache / Stelle | Wirkung |
|---|---|---|---|
| **B1** | Horizontales Clipping bei 800 px | `MAIN.md-main` `scrollWidth 681 / clientWidth 574`, `DIV 669/550` (Quellen-/Infokarten-Zeile) | W07/W08 verletzt; 1400 px sauber |
| **B2** | **App-Absturz** beim Wechsel auf „Bestand und Qualität" | `Stock.tsx:18`: `empty={!store.data?.items.length}` — `storage_get` liefert `{logicalBytes, objects, reserveBytes}` (`app/catalog.go:74–77`), kein `items`; `TypeError: Cannot read properties of undefined (reading 'length')` in `index-CBRxj_ib.js:50:78547` | Ansicht wird komplett leer (weißer Bildschirm), reproduziert 15:39:35 und 15:38:54 (`view-Bestand-und-Qualitaet.png`) |
| **B3** | Kein Datei-Download in der Infokarte; Kuration/Export ohne `snapshotId` nicht auslösbar | `infocard/exportflow.ts` implementiert `artifact_download`, ist aber nicht an die aktive Karte gebunden; `Analysis.tsx:118–119` deaktiviert Vorschau/Publikation ohne `sel.snapshotId` | M05/W01/W03 nicht erfüllt |
| **B4** | Analyse sendet unzulässiges Feld `raster` an `profile_get`; `recipe_preview` ohne Snapshot; Job-Pause auf terminalen Jobs ohne Reaktion | `INVALID_INPUT: unknown field "raster"` gegen `operations.go:analysisBase()`; UI-`recipe_preview` → `snapshot not found:`; `job_pause` bei `failed`/`succeeded` still | Analyse/Rezept im Browser nicht nutzbar; Kontrollaktionen auf terminalen Jobs stumm |
| **B5** | `delete_preview` akzeptiert erfundene Objekt-ID | Eingabe `artifact_missing_test` → Plan mit `0 logische Bytes`, „Blockiert: keine" | Löschvorschau prüft Existenz nicht (Sicherheits-/Konsistenzbefund) |

## Ehrliche Grenzen

- `job_pause`/`job_resume`/`job_cancel` wurden **nicht** auf einem laufenden Job belegt (`NOT_RUN`), weil der Fixture-Lauf schneller endete als die Klickfolge.
- `curate_preview`/`export_preview`/`export_start`/`artifact_download` waren **nicht** über den Browser auslösbar (B3), nicht weil die Backend-Ops fehlen, sondern wegen fehlender UI-Bindung/Snapshot-Auswahl.
- Kein echter externer Provider wurde kontaktiert; alle Lade-/Bestandsnachweise stammen aus dem lokalen Fixture-Proxy.
