# Dashboard-Live-Testplan · Komplette Echtzeit-Bedienung

Datum: 2026-12-30 · Branch `dev/provider-adapters` @ `d2094e6` · Status: **Plan → Ausführung im selben Zug**
Abgrenzung (Sebastian, 30.12.): **Nur Dashboard.** Der MCP-Server wird von Sebastian gebaut; dieser Plan enthält weder MCP-Server-Code noch MCP-Client-Fahrten. Bisherige Code-Tests und der reine Start-Screenshot ersetzen die Echtzeit-Bedienung **nicht** — hier wird der laufende Dienst im echten Browser (Chromium via CDP: Klicks, Selects, Eingaben, Screenshots, Netzwerkliste) durchgefahren.

## 0 · Rahmen und Stufendaten (je Stufe eigene Daten)

- **Server:** Loopback `127.0.0.1:18787`, temporäres Datenverzeichnis `/tmp/opencode/bybit-dash-live/data`, zufälliges CSRF-Token aus Env, keine Provider-Keys, kein Netz zu Bybit/Binance (CloudFront-403 ist bekannter Blocker). Screenshots/DOM/Netzwerkprotokolle unter `/tmp/opencode/bybit-dash-live/`, nicht im Repo.
- **Datensätze (strikt getrennt):**
  - `D0-basis`: sauberer Startstand, 1400 px + 800 px, Providerliste aus `capabilities_list`.
  - `D1-quellen`: Providerwechsel `binance` → `binance-us` → `bybit` → `fred` → `hydromancer` → `dukascopy`, Capability-/Instrumentauswahl, Suche, `disabledReason`.
  - `D2-infokarte`: geöffnete Infokarte, Zeitraum via Kalender (Jahr/Monat/Tag, ohne +/- Spinner), Feldauswahl, „Fehlende Daten laden"/„Vollständig laden", Bestandsbalken, Datei-Download prüfen.
  - `D3-abruf`: `fetch_plan` → `fetch_start` → `jobs_list`/`job_get` → Pause/Resume/Cancel → `coverage_get` vor/nach.
  - `D4-analyse`: bestätigter Bestand aus `D3`, Qualität/Profil/Vergleich/Stichprobe/Chart/SMA(20).
  - `D5-dataset`: Kuration (`curate_preview`/`curate_start`), Export (`export_preview`/`export_start`), **Download-Button echt klicken** und Browser-Datei nachweisen.
  - `D6-verwaltung`: `delete_preview`, `maintenance_get`; `NICHT_IN_UI`-Lücken vermerken.
  - `D7-negativ`: falscher/fehlender CSRF, ungültige Eingabe, nicht verfügbare Capability, schmaler Viewport.

## 1 · Fahrplan je Ansicht (9 Ansichten + Infokarte)

| Phase | Ansicht / Element | Echtzeit-Handlung im Browser | Beobachtungsziel |
|---|---|---|---|
| P1 | Startansicht / Layout (D0) | 1400 px + 800 px laden, Provider-Header, 9 Tabs, Inspektor, Jobleiste | W07/W08/W13: Provider oben, keine Zerlegung bei voller Breite; **bekanntes 800-px-Clipping prüfen** |
| P2 | Quellen und Märkte (D1) | Provider-Select durch alle Provider, Capability-Select, Suche, Instrumentzeile anklicken | dynamische Inventarliste, `access_required`/`blocked` mit Grund sichtbar, Auswahl konsistent zurückgesetzt |
| P3 | Infokarte (D2) | Instrument-Knopf öffnet Karte; Kalender Jahr/Monat/Tag; Feldauswahl (Turnover-Default); Ladeaktionen; Balken; Download-Button prüfen | `profile_stock_get`/`profile_load` live, grüner Bestand nach Laden, verspätete Antwort verworfen, **M05-Downloadlücke ehrlich festhalten** |
| P4 | Abdeckung und Abruf (D3) | Zeitfensetzen, Plan/Start, Fortschritt, Pause/Resume/Cancel | `coverage_get`/`fetch_plan`/`fetch_start` echt; kein selbst gesetztes LIMIT; Lücken schließen sich |
| P5 | Jobs (D3) | Jobliste öffnen, gestarteten Job samt Inhalt/Lücken/Fehler ansehen | W06: Liste zeigt Daten, nicht nur IDs |
| P6 | Bestand und Qualität (D4) | Bestands-/Qualitätsanzeige nach Abruf | `storage_get`/`quality_get` stimmen mit neuem Bestand |
| P7 | Analyse und Metadaten / Chart (D4) | Analyse laufen lassen, Chart + SMA(20) | begrenzte Aggregate, Warm-up ohne falsche Null |
| P8 | Kuration und Dataset (D5) | Vorschau → Start → **Datei-Download auslösen** | `curate_preview`/`export_preview`/`export_start`/`artifact_download`; Datei im Download-Verzeichnis nachweisen |
| P9 | Verwaltung / Wartung (D6) | Löschvorschau, Wartungsbefund | `delete_confirm`/`audit_list`/`maintenance_report` = `NICHT_IN_UI` dokumentieren |
| P10 | Negativfälle (D7) | nicht wählbare Capability, schmaler Viewport, Fehlermeldung sichtbar machen | sichtbarer Fehlercode statt stummem Abbruch |

## 2 · Belegformat und Abnahme

Pro Phase: `Zeit · Ansicht · Klick-/Eingabekette · ausgelöste Operation(en) aus Netzwerkliste · DOM-Zustand/Antwort · Screenshot 1400 px + 800 px · PASS / FAIL / ABWEICHUNG`. Am Ende eine eigene Evidence-Datei `docs/steuerung/2026-12-30-dashboard-live-ergebnisse.md` mit vollständiger Matrix, allen echten Abweichungen und sauberem `git status`.

**Regel:** Kein Schritt wird als PASS gezählt, wenn nur HTML gelesen oder `curl` gerufen wurde — Beleg ist immer der echte Browserlauf. Gefundene Fehler/Clipping/fehlende Buttons werden eingetragen, aber **nicht** in diesem Zug repariert (Code-Änderung braucht gesondertes GO).
