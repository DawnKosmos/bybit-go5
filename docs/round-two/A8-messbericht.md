# A8 · Messbericht (E8c, Serverzeit)

Referenzumgebung: Linux amd64, Go 1.27.5, Node 26.13.1, statischer
Vite-Build (lokale Assets, keine Fremdaufrufe).
Fixture: 1000000 echte Bars in 100 Parquet-Partitionen à 10000 Bars, 10000
Katalogeinträge, 30 warme Wiederholungen, p95 nach Nearest Rank.
Kein Providerverkehr.

| Messung | Kalt | p95 warm | Ziel (05) | Status |
|---|---|---|---|---|
| chart_get (200 Punkte, 1 Mio. Bars Bestand) | 165.80 ms (23695 B) | 177.98 ms | < 500 ms | PASS |
| catalog_list (10000 Einträge) | 16.43 ms (1030544 B) | 17.99 ms | < 100 ms Auswahl | PASS |

Browser-Rendering, Kaltstart < 2 s, 10 Mount/Unmount-Zyklen und
p95 der lokalen Auswahlreaktion: siehe Abschnitt „Sichtbare Browserfahrt“
(Chromium, DISPLAY=:0), sofern E8C_BROWSER=1 ausgeführt.
<!-- E8C-BROWSER -->
## Sichtbare Browserfahrt (Chromium, DISPLAY=:0)

Referenz: Chrome/159.0.8154.58, 1 Mio. Bars / 100 Instrumentoptionen / 10.000 Katalogeinträge,
statischer Vite-Build (Buildhash im Commit), p95 nach Nearest Rank,
sichtbarer Fensterbetrieb (kein --headless), CDP-Klickweg:
Quellen → Chart (30 Wechsel) → Heatmap (30 lokale Auswahlen) →
10 Mount/Unmount-Zyklen über die mount()-Schnittstelle.

| Messung | Ergebnis | Ziel (05) | Status |
|---|---|---|---|
| Erster bedienbarer Bildschirm (kalt) | 64.20 ms | < 2000 ms | PASS |
| Chart-Wechsel p95 warm (30 Läufe, erster 594.80 ms) | 44.20 ms | < 500 ms | PASS |
| Lokale Auswahlreaktion p95 (30 Läufe) | 47.80 ms | < 100 ms | PASS |
| Mount/Unmount (10 Zyklen, Canvas/Root/Intervals) | sauber | keine Reste | PASS |
| Netzwerk (26 Anfragen; extern / Fehler / max. Antwort) | 0 / 0 / 472563 B | keine Fremdaufrufe, ≤ 1 MiB | PASS |

Kein Providerverkehr (Fixture-Zähler 0), keine Console-Fehler.
