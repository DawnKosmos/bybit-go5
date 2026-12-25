# A8 · Messbericht (E8c, Serverzeit)

Referenzumgebung: Linux amd64, Go 1.27.5, Node 26.13.1, statischer
Vite-Build (lokale Assets, keine Fremdaufrufe).
Fixture: 1000000 echte Bars in 100 Parquet-Partitionen à 10000 Bars, 10000
Katalogeinträge, 30 warme Wiederholungen, p95 nach Nearest Rank.
Kein Providerverkehr.

| Messung | Kalt | p95 warm | Ziel (05) | Status |
|---|---|---|---|---|
| chart_get (200 Punkte, 1 Mio. Bars Bestand) | 159.66 ms (23695 B) | 172.61 ms | < 500 ms | PASS |
| catalog_list (10000 Einträge) | 14.51 ms (1030544 B) | 19.25 ms | < 100 ms Auswahl | PASS |

Browser-Rendering, Kaltstart < 2 s, 10 Mount/Unmount-Zyklen und
p95 der lokalen Auswahlreaktion: NOT_RUN (kein Headless-Browser in der
Abnahmeumgebung). Leistungsabnahme für die UI bleibt daher offen;
Serverzeit ist mit Partition-Pruning gemessen (02/05).
