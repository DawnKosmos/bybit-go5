# A8 · Dashboard, Abnahmematrix E1–E8 und Dependency-Gate

Stand: Branch `dev/data-monster`, `marketdata/`. Offline-Abnahme gegen
synthetische Fixtures; Live- und Legacy-Pfade strikt getrennt
ausgewiesen. Keine grünen Platzhalter.

## Dependency-Gate (01, A8 Web-Stack)

| Paket | Version | Lizenz | Zweck / Prüfung |
|---|---|---|---|
| react, react-dom | 19.2.7 | MIT | UI-Runtime, statischer Build |
| typescript | 5.9.3 | Apache-2.0 | `strict` + `noUncheckedIndexedAccess`, `tsc --noEmit` grün |
| vite | 7.3.2 | MIT | statischer Build, `base: './'`, keine Node-Voraussetzung für Go-Nutzer |
| tailwindcss, @tailwindcss/vite | 4.3.3 | MIT | semantische Theme-Tokens |
| @radix-ui/react-dialog, -select | 1.1.23 / 2.3.7 | MIT | zugängliche Dialoge/Auswahl |
| @tanstack/react-query, -table, -virtual | 5.101.2 / 8.21.3 / 3.14.6 | MIT | Serverzustand, Tabellen/Virtualisierung |
| lightweight-charts | 5.4.0 | Apache-2.0 | Kerzen/Volumen/SMA, lazy chunk, sichtbare TradingView-Attribution |
| echarts (core/heatmap) | 6.1.0 | Apache-2.0 | statistische Heatmap, lazy chunk |

Keine nativen Abhängigkeiten, kein CDN, keine Telemetrie, keine externen
Schriftarten; CSP `default-src 'self'` im eingebetteten Go-Handler.
`package-lock.json` fixiert transitiv alle Versionen, `npm run build`
erzeugt `dist/` (eingebettet per `//go:embed dist`).
Hinweis: `@vitejs/plugin-react@5.2.0` verlangte eine im Registry nicht
vorhandene Babel-Version; Vite/esbuild kompiliert JSX für den statischen
Build ohne dieses Dev-Plugin (keine Laufzeitauswirkung).

## Dashboard-Umsetzung (05)

Zehn Ansichten über eine Mount-Funktion (`mount(target, cfg)` mit
Rückgabefunktion zum Aufräumen): Quellen und Märkte, Abdeckung und Abruf,
Jobs, Bestand und Qualität, Analyse und Metadaten, Chart, Kuration und
Dataset, Verwaltung, Wartung plus persistente Jobleiste und Inspektor.
Auswahlkaskade ohne Freitext für Provider/Instrument/Intervall;
UTC-Kalender mit begrenzten numerischen steppern, kein DST; Abbruch
alter Anfragen und neue Query-Keys bei Elternwechsel; Polling nur bei
sichtbarer Jobleiste und aktiven Jobs (2 s); Chart- und Heatmapmodule
werden erst beim Öffnen geladen; 215/320-px-Layout mit Drawer unter
1280 px und einspaltig unter 768 px.

## E1–E8 Abnahmematrix (offline / live / extern)

| Fall | Beleg | Offline | Live / extern |
|---|---|---|---|
| E1 Normalfall | `TestE1Normalfall`: HTTP-Plan → MCP-Start, 25 finale Bars, 0 Requests, Qualität 1, SMA(20) Warm-up 19 null + 100.5, Export kleineres Fenster/Teilfelder, gleicher Fingerprint beider Kanäle | PASS | NOT_RUN |
| E2 Revision | `TestE2Revision` + `TestSMAGapRestartsRun`: 02-Orakel 4/5 → 5/5, alter Chart/Export unverändert, strenge Mindestquote scheitert nur beim alten Export | PASS | NOT_RUN |
| E3 Isolation | `TestE3IsolationAndNullRequests`, A4-Worker-Tests: gleiche Idempotenz → ein Job, vollständiger Folgeauftrag → 0 Providerrequests; gestörte Serie isoliert über `FetchError`-Pfad | PASS | NOT_RUN |
| E4 Grenzen | `TestE4LimitsIdenticalBothChannels`: ungültige Kombination, abgelaufener Plan, fremder Cursor, fehlendes Recht, OVER-Budget LIMIT mit Rastervorschlag, Kleindataset-Stichprobe reduziert — identisch HTTP/MCP | PASS | NOT_RUN |
| E5 Verwaltung | `TestE5Verwaltung`, `TestDeletePreviewBlockedAndConfirmGated`, `TestDeletionAndRestartMatrix`: Pin/Kind blockiert, geänderte Referenz → STALE_PLAN, freigestellter Fall übersteht Neustart, Wiederabruf plant Lücke | PASS (simulierter Operator) | BLOCKED (echte OS-Betreiberidentität fehlt, 09 R3) |
| E6 Datenzeit | `TestE6Datenzeit`, `TestCurateMLNoFutureAndParquet`: Schaltjahr/Monatswechsel/Listing, offene letzte Kerze ausgeschlossen, späte Revision, Label über Splitgrenze und `labelAsOf` ausgeschlossen, keine Zukunftsfeatures | PASS | NOT_RUN |
| E7 Betrieb | `TestE7BetriebAndRedaction`, A2-Crashmatrix, `readVerified`: beschädigte CAS-Partition fail-closed (SHA-256), Retry/Limit sichtbar, keine Secrets in Antwort/Audit/Diagnose (`redactSecrets`) | PASS offline | NOT_RUN (Sequenzbruch-/Resync-Buch ist B1-Streamvertrag) |
| E8 Bestandsschutz | **E8a** `TestE8aRootBuildAndExamples`: Root-Build grün, Root-Diff leer, Baseline-Kompilierfehler unverändert. **E8b** Legacy-CSV: `BLOCKED` (kein Verbraucher, 09 R3). **E8c** `TestE8cMillionBarMeasurementAndNoProviderTraffic` + `A8-messbericht.md`: 1 Mio. echte Bars, 10.000 Katalogeinträge, 30 Warmläufe, kein Providerverkehr | E8a PASS, E8b BLOCKED, E8c Server PASS / Browser NOT_RUN | Legacy BLOCKED, Browser-Messung NOT_RUN |

## Messung und ehrliche Restgrenzen

- Serverzeit mit 1 Mio. Bars/10.000 Einträgen: erster Lauf mit
  100.000-Bars-Partitionen ergab Chart-p95 900,96 ms (Zielverfehlung).
  Nach Partition-Pruning und 10.000-Bars-Partitionen (bei unverändert
  1 Mio. Bars) Chart-p95 176,74 ms (< 500 ms), Katalog-p95 16,20 ms.
  Rohmesswerte und Methode in `A8-messbericht.md`.
- Browser-Rendering p95 < 500 ms, lokale Auswahlreaktion < 100 ms,
  Kaltstart < 2 s und zehn Mount/Unmount-Zyklen: **NOT_RUN** (kein
  Headless-Browser in der Abnahmeumgebung). Die UI-Leistungsabnahme
  bleibt offen; Schwellen wurden nicht gesenkt.
- Live-Provider, B1-Streams, B2 zweiter Provider und Legacy-CSV bleiben
  gesondert freizugeben. Gesamtstatus daher nicht „PASS“, sondern
  offline bestanden mit benannten BLOCKED/NOT_RUN-Pfaden (06 §Abnahmestatus).
