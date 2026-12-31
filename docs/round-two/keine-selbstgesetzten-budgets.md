# Lernbeispiel · Keine selbst gesetzten Begrenzungen mit manueller Folgarbeit

Datum: 30.12.2026 · Branch `dev/provider-adapters` · Auslöser: `LIMIT: Abruf überschreitet das Budget — Zeitraum aufteilen`

## Aktuelle Situation

Beim Laden eines größeren Zeitraums über die Instrumentkarte erschien:

`LIMIT: Abruf überschreitet das Budget — Zeitraum aufteilen`

Die Meldung stammte **aus unserem eigenen Code**, nicht vom Anbieter:
- `marketdata/app/profile_fetch.go`: `plan.Feasible = plan.EstRequests <= budget.MaxRequests && plan.EstBytes <= budget.MaxBytes`, danach `LIMIT` vor `Worker.RunJob`.
- `marketdata/dashboard/src/components/infocard/InfoActions.tsx` und `app/profile_load.go` setzten `maxRequests: 100`, `maxBytes: 536870912`.
- Mit `PageMinutes = 200` (`app/plan.go`) entsprachen 100 Requests ~20.000 Minuten (~13 Tage 21 Std.). Ab darüber blockierte die Karte den Abruf, **bevor** eine einzige Provider-Seite geholt wurde.
- Das echte Anbieterverhalten (429, Timeouts, Retry-After) wird dagegen vom Worker mit Retry und Checkpoint behandelt; es erzeugt andere Codes (`RATE_LIMITED`, `PROVIDER_DOWN`).

## Die falsche Reaktion

Die erste Antwort auf die Meldung lautete: *„Zeitraum in Stücke ≤ ~13 Tage splitten."* Das war ein Fehler in der Denkweise, nicht nur ein unbequemer Rat:

1. Wir hatten uns eine Grenze selbst gesetzt, die der Anbieter nicht verlangt.
2. Danach sollten Nutzer die Arbeit dieser selbst gesetzten Grenze manuell aufteilen — zusätzliche Klicks, zusätzliche Jobs, zusätzliche Fehlerquellen, mehr Koordinationsaufwand.
3. Damit wurde ein technisch schon gelöstes Problem (seitenweises Publizieren mit Checkpoint) in Handarbeit zurückübersetzt.

Grundsatz: **Eine selbst gesetzte Beschränkung, die dem Nutzer zusätzliche manuelle Schritte auferlegt, ist kein Schutz, sondern ein selbst verursachter Aufwand.** Echte Grenzen sind Anbieter- und Systemgrenzen (Rate-Limit, Netz, Speicher, Rechte) — keine erfundenen Planungsdeckel.

## Umsetzung

- `unboundedProfileBudget()` in `app/profile_fetch.go` hält den bestehenden 03-Planner-/Job-Vertrag positiv (`MaxRequests`/`MaxBytes` > 0), ohne eine eigene Schranke zu setzen; die `LIMIT`-Prüfung und der `budget`-Parameter von `profile_load` entfallen (`app/operations.go`, `InfoActions.tsx`).
- Der Worker holt weiterhin in Provider-Seiten (`PageMinutes = 200`), publiziert **jede** Seite über `PublishBarsPage` in den Parquet-/CAS-Katalog und setzt danach einen Checkpoint (`app/worker.go`).
- Nach Abbruch, Crash oder RecoverInterruptedJobs liest `profile_load` über `targetRows`/`parquetCatalogRows` den bestätigten Katalog und berechnet in `profileWorkRanges` ausschließlich die verbleibenden Lücken. Ein erneuter Lauf lädt nur die restlichen Daten nach — ohne manuelle Zeitraumzerlegung und ohne Duplikate.
- `Panels.tsx` und `actiongates.ts` sind als historisch markiert; die aktive Karte nutzt `profile.ts`.

## Deterministische Belege

- `app/profile_resume_test.go`:
  - `TestProfileLoadHasNoSelfImposedRequestBudget`: 15 Tage / 108 Provider-Seiten (> alter 100-Request-Grenze) laden vollständig ohne `LIMIT`.
  - `TestProfileLoadResumesRemainingPagesFromCatalogAfterAbort`: nach hartem Abbruch nach 2 von 3 Seiten ist der Job `partial`, die 2 Seiten liegen im Katalog; der Fortsetzungslauf holt genau **1** restliche Seite und schließt den Bestand ohne Lücken.
- `go test ./...`, `go vet ./...`, `npm test`, `npm run build` grün.

## Merksatz für künftige Arbeit

> Keine künstlichen Obergrenzen erfinden, die den Nutzer zur manuellen Zerlegung zwingen. Alles, was der Provider liefert, wird seitenseitig, geprüft und checkpointet in den Parquet-Katalog übernommen; die Wiederaufnahme kommt aus dem Katalog, nicht aus Handarbeit. Nur echte Anbieter-, Rechte- oder Systemgrenzen dürfen sichtbar stoppen — und dann mit konkreter Ursache, nicht mit einem selbst gebauten Deckel.
