# Dashboard-Live-Testplan v2 · Audit-Lücken geschlossen

Datum: 2026-12-30 · Ersetzt `2026-12-30-dashboard-live-testplan.md` für alle Folgefahrten. Grundlage: `2026-12-30-plan-luecken-audit.md` (L1–L13) + Befunde B1–B5 aus dem ersten Browserlauf. **GO: Sebastian „full todo active go“ (30.12.)** — gilt für Plan, Fixes B1–B5 und Browser-Wiederholung. MCP-Server bleibt Sebastians Teil; Live-Provider (Stufe 6) weiter nur mit eigenem GO.

## Änderungen gegenüber v1 (jeweils Audit-ID)

| Audit | v2-Regel |
|---|---|
| L1 | **D3b-langlauf:** separates Fixture-Profil mit künstlicher Seitendauer (z. B. 2 s/Seite über die Fixture-Proxy-Antwortzeit), damit ein Job im Zustand `running` per Klick pausierbar ist. Erst dann `job_pause`→`job_resume` (nur Restseiten) und `job_cancel` als echte Browser-Handlung. |
| L2 | **Snapshot-Handoff als eigener Schritt** nach jedem Laden: `snapshots_list(seriesId)` → neuesten Stand in die Auswahl übernehmen (`SnapshotPicker`), erst danach Analyse/Chart/Kuration. Übergabe nur über benannte ID, nie über geteilte Fixture-Zustände. |
| L3 | **Modi-Matrix:** `history` und `backfill` je eigener Datensatz; `live` nur mit eigenem GO (UI-Label „separat freizugeben“); `revalidate` = `NICHT_IN_UI` (fehlt im Modus-Select, `Coverage.tsx`). Budget: der von der UI gesendete `budget`-Wert wird aus der Netzwerkliste belegt (kein selbst gesetztes LIMIT). |
| L4 | **W05 ehrlich:** 2-Monate-Range (PT1M) im Fixture mit sichtbarem Paging (Seiten à 200 min). Scheitert das Fixture an der Datenmenge, wird W05 als `NOT_RUN` mit Grund geführt — nicht still auf 2 Tage geschrumpft. |
| L5 | **D8-restart:** Server während laufender/fertiger Fahrt neu starten → Bestand (`profile_stock_get`/`storage_get`), Jobs (`failed·interrupted` sichtbar) und Download-Bytes nach Reload bytegleich prüfen. |
| L6 | **D7 v2 negativ:** zweiter Actor (nur `read`) für Rechtefälle; CSRF-falsch/fehlend per Direktaufruf mit manipuliertem Header (nicht per UI-Klick); Wildcard-Bindung `0.0.0.0` muss beim Serverstart fail-closed scheitern; Provider-403/429 als Fixture-Fehlerantwort mit sichtbarem Fehlercode. |
| L7 | **Lösch-Positivpfad** erst mit MCP-Server (Sebastian): Wegwerf-Artefakt → `delete_preview` → `delete_confirm` mit `approvalId` → `audit_list` → Artefakt weg. Bis dahin nur Negativseite (fehlende ID muss blockieren, B5). |
| L8 | Je Provider (bybit/binance/binance-us) ein echter Lade-Datensatz über dessen Capability; Feldwechsel (Turnover-Default → weiteres Feld) und Instrumentsuche mit Evidenz. |
| L9 | Zählung korrigiert: **12** Ops fehlen im Dashboard-Src + `artifact_download` funktional ungebunden (wird mit B3-Fix gebunden). |
| L10 | Belegformat v2: Screenshot 1400 px **und** 800 px je Phase **oder** explizites `NOT_RUN` je fehlender Breite; Phasen-IDs aus v1-Platzziffern (P6=Bestand, P7=Analyse) bleiben bindend. |
| L11 | CI-Beleg: `.github/workflows/ci.yml` (seit `98d631d`) ist Ist; als Stufe-5-Evidenz zählt nur ein grüner GitHub-Lauf für den Branch, nicht die Datei allein. |
| L12 | Je Befund B1–B5: deterministischer Regressionstest **vor** Browser-Wiederholung; Abnahme = Test grün + Phase im Browser PASS. |
| L13 | MCP-Vertrag klärt Sebastian beim Bau; Maintainer prüft danach: 41 Tools aus `operationCatalog()`, `CallChecked`, Fehlerform, Actor-Injektion, stdio **oder** Loopback (nie extern, `docs/localhost-only-vorgabe.md`). |

## Fahrplan v2 (Stufendaten strikt getrennt)

| Phase | Datensatz | Handlung | Abnahme |
|---|---|---|---|
| P1 | D0-basis | Start 1400+800 px, 9 Tabs, Inspektor, Jobleiste | kein Clipping (B1), Provider oben |
| P2 | D1-quellen | alle 6 Provider je ein Lade-Minimaldatensatz; Suche; Feldwechsel in der Infokarte | `disabledReason` sichtbar; IDs nur aus Discovery |
| P3 | D2-infokarte | Kalender, `missing`+`full`, Bestandsbalken, **Datei herunterladen** (B3) | Browser-Datei mit Hash = Katalog (L10) |
| P3h | D2h-handoff | `snapshots_list` → Stand in Auswahl (L2) | `sel.snapshotId` gesetzt, sichtbar im Picker |
| P4 | D3-abruf | Modi history/backfill je ein Lauf, Budget-Wert belegt (L3) | PlanHash/Job-ID aus Netzwerkliste |
| P4b | D3b-langlauf | laufender Job: Pause → Resume (Rest), Cancel (L1) | Zustandswechsel je Klick sichtbar |
| P5 | D3-jobs | Jobliste mit Inhalt (Serie/Zeitraum/Fehler) | W06 |
| P6 | D4-bestand | Bestand und Qualität | **kein Absturz (B2)**, Zahlen = `storage_get`+`catalog_list` |
| P7 | D5-analyse | Qualität/Profil (ohne `raster`, B4), Vergleich, Chart+SMA(20) mit Warm-up | Fehlercodes sichtbar, keine falsche Null |
| P8 | D6-dataset | Kuration Vorschau→Start, Export, Download-Klick | Datei im Download-Verzeichnis, Hash gleich |
| P9 | D7-verwaltung | Löschvorschau: existierende ID vs. erfundene ID (B5) | erfundene ID = „Blockiert: not-found“ |
| P10 | D8-restart | Server-Neustart, Bestand/Jobs/Download danach (L5) | bytegleich, `failed·interrupted` sichtbar |
| P11 | D9-negativ | Rechte-Actor, CSRF-Injektion, Wildcard-Start, 403/429 (L6) | Fehlercode je Fall, keine stille Mutation |
| P12 | D10-w05 | 2-Monate-Fahrt mit Paging (L4) | Seitenzahl/Checkpoint in Jobliste; sonst `NOT_RUN` begründet |

Reihenfolge der Umsetzung: erst Fixes B2 → Handoff/B3/B4 → B5 → B1 (L12), dann P1–P12 als Browser-Wiederholung. Stufe 6 (echte Live-Provider) bleibt `NOT_RUN` bis zu Sebastians gesondertem GO.
