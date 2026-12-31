# A6 · Analyseadapter, Metriken, SMA, Chart, Kuration, ML-Parquet

Stand: `marketdata/`-Modul, Branch `dev/data-monster`. Offline-Nachweis
je Paketmatrix (06): Metrik-/SMA-Orakel, ML-Revisions-/Split-Test,
Rezept-Hash, Limits. Live-Status bleibt NOT_RUN.

## Geliefert

- **profile_get** teilt den Row-Vertrag mit quality_get (03): gleiche
  Handler, gleiche Registry. Neue Metriken (04 v1): Verteilung
  close/volume (min, p50/p95 nearest-rank, max — exakte Dezimalwerte),
  `return-volatility` (Stichproben-Std der letzten ≤20 Log-Returns, float
  an Scale 18 gerendert, WHY im Code), `revision-count` (abweichende
  Slots getrennt von identischen Duplikaten). `latency-*` ist ehrlich
  null mit Grund: Bar-Snapshots speichern keine
  Publikations-/Empfangszeiten.
- **chart_get**: Raster PTnM/PTnH/PnD, UTC-Buckets, OHLCV-Aggregation
  (erstes Open, max High, min Low, letztes Close, Summen nur bei
  vollständiger Feldpräsenz), Gap-/Partial-/Provisional-Masken.
  Budgetüberschreitung → LIMIT mit vorgeschlagenem gröberem Raster,
  kein stilles Umschalten.
- **indicator_get**: SMA v1 (2–500, Default 20) über finale Closekurse,
  Warm-up aus N−1 vorherigen Bars desselben Snapshots, Lücke startet
  Lauf neu, Ausgabezeit = Ende der letzten verwendeten Kerze, Mittel
  als exakter Rational → Scale-18-Rundung dokumentiert.
- **compare_get**: exakt zwei Serien, Matched/Unmatched-Zählung ohne
  Füllwerte, exakte A−B-Differenzen, Pearson auf paarweisen
  Log-Returns (null bei n<2/konstant), `comparisonRaster` bei
  abweichenden Intervallen sonst UNAVAILABLE.
- **curate_preview/start**: Schrittvokabular v1 aus 09
  (project, resample, asOfJoin, pastImpute, indicator, qualityGate,
  split, scale) — unbekannte Schritte/Parameter INVALID_INPUT.
  pastImpute nur aus Vergangenheit mit Altersgrenze + Maske im
  Artefakt; scale nur trainingFit (Train-Parameter eingefroren);
  qualityGate blockiert Start mit QUALITY_GATE. Ergebnis: JSON-Artefakt
  (Rows+Report) im CAS, hashgebundener Idempotenz-Job wie A5-Export.
- **ML**: compute.BuildExamples — Features nur finale Bars mit
  endExclusive ≤ t (keine Zukunftswerte, per Test bewiesen), Label
  `close-v1`/`log-return-v1`, LabelAsOf-Beobachtbarkeit, Splits
  disjunkt/geordnet mit Embargo ≥ Horizont, Split-überschreitende
  Beispiele ausgeschlossen. Aggregation v1: letzter vorhandener Wert
  je Feld im Fenster (rezeptgebunden). ML-Parquet-Ausgabe mit
  Roundtrip-Test; strict/simulated getrennte Fingerprints.
- **Rezepte**: recipe_preview (kanonischer Hash über Operation,
  Snapshots, gebundene Parameter), recipe_save (immutable Versionen,
  expectedVersion-Pflicht), recipe_get, recipe_run (gleiche Handler
  wie Live — identische Werte/Masken, Ergebnisartefakt + ResultHash
  ohne Laufzeit/Job-ID), recipe_result_get (gebundener Cursor,
  Limit ≤100). Analyseexporte analysis-json/-csv über
  export_preview/start mit resultArtifactId — nur Aggregate.
- **Snapshot-Lesung**: `snapshot_id` ist der logische Snapshot; die
  Lesung vereint alle unveränderlichen Manifeste dieser ID in
  Publikationsreihenfolge (mehrere Serien/Seiten je Snapshot).
  Revisionen erhalten neue Snapshot-IDs (Worker-Muster), alte
  Manifeste bleiben unverändert.

## Ehrliche Grenzen (v1)

- Publikations-/Empfangs-Zeitachsen (latency, asOfStrict) sind für
  Bars nicht gespeichert → null/UNAVAILABLE mit Grund statt erfundener
  Werte. ML-Strict bedeutet hier: Feature-Sichtbarkeit über
  endExclusive ≤ t; Empfangssicht folgt mit Capture-Zeiten im Bar-
  Vertrag (spätere Version).
- ML-Featurefelder im Parquet: die sechs Bar-Felder (letzter Wert);
  abgeleitete Felder (z. B. SMA) laufen über das Kurations-JSON.
- Chart/Indicator `execution: job` ist interaktiv v1 (UNAVAILABLE);
  Jobmodus folgt der A7-Härtung.

## Nachweis

`go test ./...`, `go vet ./...`, `-race` app/storage/bybit grün.
Neue Tests: `a6_chart_test.go` (Profile, Chart-Aggregation/Gap/Limit,
SMA-Orakel 20er + Gap-Neustart), `a6_compare_test.go`,
`a6_curate_test.go` (Impute-Maske, Gate, Split/Skala),
`a6_recipe_test.go` (ML ohne Zukunftswerte + Parquet-Roundtrip,
Rezept-Lifecycle, Analyseexport). Root-Modul unverändert.
