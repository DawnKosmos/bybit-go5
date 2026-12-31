# 08 · Maintainer-Ergebnis zum Planstand (A0-Preflight)

Stand: 25. Dezember 2026. Grundlage: `plan/round-two` auf diesem Arbeitsstand. Dieses Dokument ist ein **Befund- und Abgrenzungsergebnis**, keine Implementierung, keine Freigabe und keine grüne Abnahme. Es hält fest, was der Plan selbst und der eingecheckte Repository-Stand für den Einstieg in A0 hergeben.

**Scope-Grenze (WHY):** Maschinen-, Toolchain-, Installations-, Branch- und Freigabethemen sind bewusst ausgeschlossen. Sie gehören in die operative Zuständigkeit und nicht in den fachlichen Planvertrag; eine Vermischung würde den Planstand mit flüchtigen Host-Zuständen belasten und spätere Reviews verfälschen.

## 1 · Planstatus und Einstiegsvoraussetzungen

| Beleg | Feststellung |
|---|---|
| `README.md:3` | „Status Planung. Kein Implementierungsauftrag.“ Der Ordner liefert eine Planung, keinen freigegebenen Codingauftrag. |
| `07-audit.md:7` | „Für einen unbegleiteten Gesamtauftrag A1–A8/B1/B2 ist der Plan noch nicht deterministisch genug. Ein Codingmodell kann A0 beginnen.“ |
| `07-audit.md:108` | „Die konkreten maschinenlesbaren Schemas, versionsgebundenen Dependency-Entscheidungen, Fixture-Ergebnisse und Providerbelege entstehen erst in den zugeordneten Umsetzungspaketen“; „Keine Implementierungsfreigabe durch diesen Planungscommit.“ |
| `README.md:18` | Vor dem Codingauftrag sind Auftrag, erlaubter Branch, Ausführungsumgebung, Paketnummer und Netzfreigabe zu prüfen. Ohne Freigabe nur lokale Fixtures; keine echten Providerabrufe aus Tests oder beim Start. |
| `06-umsetzung.md:3` | „Nur für einen späteren ausdrücklichen Codingauftrag. … Keine ungeprüfte Fähigkeit aktiv schalten.“ |
| `07-audit.md:90` | F1–F13 sind „planerisch adressiert“; das bedeutet nicht implementiert, getestet oder live verifiziert. |

**Konsequenz:** Ein „vollständiger Umsetzungsplan“ im Sinne von fertigen Schemas und Verträgen liegt nicht vor. Der dokumentierte sichere Einstieg ist A0; A1–A8/B1/B2 verlangen eine gesonderte Paketbeauftragung mit sukzessiver Schema- und Vertragsfestlegung.

## 2 · Repo-Baselinebefunde für A0

| ID | Beleg | Befund | Auswirkung auf A0 |
|---|---|---|---|
| A0-R1 | `account_test.go:10`, `market_test.go:10`, `authentification_test.go:12`, `authentification_test.go:18`, `authentification_test.go:26` | Drei Root-Tests nutzen Live-Ziele (`URL`/`TESTURL`); `authentification_test.go:12` liest `api_key_live.txt` und `:26` ruft `PlaceOrder` auf. | `go test ./...` ist kein Offline-Nachweis. `06-umsetzung.md:23` verlangt vor dem Ausführen die Prüfung auf externe Nebenwirkungen und Trennung von Offline-Tests und genehmigten Integrationsläufen. |
| A0-R2 | `.gitmodules:2`, `libs/bybit-docs`, `Makefile:25`, `02-daten.md:51` | Dokumentations-Submodul ist im eingecheckten Arbeitsstand leer (`git submodule status --recursive` zeigt `-e2e33c3…`). | `make generate` und der quellengebundene Inventar-Snapshot setzen eine initialisierte Quelle voraus; ohne diese bleibt der Inventarstand unvollständig. |
| A0-R3 | `grep -rni csv --include="*.go" .` → 0 Treffer; `docs/round-one/round-one-inventory-and-ideas.md:7` | Kein CSV-Leser/-Schreiber im Repository; Round one verortet CSV in einer externen Anwendung, nicht im Bibliothekskern. | `06-umsetzung.md:25`: Legacy-Profil gesperrt, Kompatibilität ungeprüft, keine Gesamtabnahme. `06-umsetzung.md:71`: E8 → `BLOCKED`, nicht `FAIL` und nicht grün. Neue CSV-/Parquetprofile bleiben unabhängig abnehmbar. |
| A0-R4 | `Makefile:29`, `README.md:3`, `06-umsetzung.md:23` | `make check` umfasst `go vet ./...` und `go build ./...`; `make regen` aktualisiert den Dokumentationsstand und gehört nicht zur Baseline. | Baseline-Prüfung und generatorische Aktualisierung sind getrennt zu führen; `make regen` darf die Plan-Baseline nicht verändern. |

**WHY A0-R1:** Ein pauschaler Testlauf würde eine reale Order auslösen und Secrets aus einer Datei verarbeiten. Der Befund ist deshalb explizit festgehalten, damit spätere Sessions den Testbefehl nicht als harmlosen Offline-Check missverstehen.

## 3 · Planseitig offene Verträge und Grenzen

| Beleg | Offene Entscheidung | Vertragslage bis zur Entscheidung |
|---|---|---|
| `01-architektur.md:7` | Importpfad, Version und tatsächlicher Distributionsort für Veröffentlichung des `marketdata/`-Moduls. | Lokale Entwicklung über verschachteltes Modul und temporären Workspace; keine still gegen eine abweichende Upstream-Version testen. |
| `03-operationen.md:52`, `05-dashboard.md:43` | Unabhängige OS-Identität für die Betreiberfreigabe von `delete_confirm`. | Ohne Trennung ist Löschbestätigung gesperrt; kein Fallback über UI oder MCP, keine automatische Aufweichung. |
| `02-daten.md:51`, `06-umsetzung.md:60` | Vollständiger Bybit-Inventar-Snapshot und einzelne Live-Status je Zeile. | A3 bedient nur den Spot-PT1M-Barpfad; B1 bleibt außerhalb der ersten A8-Produktabnahme. Ohne genehmigte Probe bleibt Live-Status offen und die fachliche Abnahme partiell. |
| `06-umsetzung.md:71` | Externer CSV-Verbraucher und zugelassene Live-Proben. | Fehlender Nachweis → `BLOCKED` für die betroffene fachliche Gesamtabnahme; keine grünen Platzhalter. |
| `07-audit.md:92–106` | Maschinenlesbare Operation-Schemas, versionsgebundene Dependency-Entscheidungen, Fixture-Ergebnisse. | Entstehen in den jeweiligen Paketen A1–A8; A1 etabliert Registry und minimale Transport-Harness (`06-umsetzung.md:53`), A7 härtet die realen Transporte. |

## 4 · Einordnung in die Abnahmematrix (06)

| Fall | Status dieses Preflights | Grund / Beleg |
|---|---|---|
| A0 Baseline, Dependency- und CSV-Gate | `NOT_RUN` (fachlicher Befund dokumentiert) | Keine Implementierung; Repo-Befunde A0-R1 bis A0-R4, `06-umsetzung.md:57`. |
| A1–A8, B1, B2 | `NOT_RUN` | Kein Paket beauftragt; `README.md:3`, `README.md:18`. |
| E8 Legacy-CSV-Referenzlauf samt Resume | `BLOCKED` | Kein Verbraucher im Repo; A0-R3, `06-umsetzung.md:71`. |
| Live-Abnahmen A3/A4/B1/B2 | `NOT_RUN` / `BLOCKED` ohne Netzfreigabe | `README.md:18`, `06-umsetzung.md:71`. |

**WHY Statusdisziplin:** `NOT_RUN` und `BLOCKED` werden strikt getrennt und niemals als `PASS` geführt (`06-umsetzung.md:71`). Ein Root-Build ersetzt weder den Verbrauchernachweis noch eine Paketabnahme.

## 5 · Nächster zulässiger Schritt

1. A0 als eigenständiges Paket beauftragen: Root, Generator, Beispiele, CSV-Verbraucher und die zulässige Testumgebung gegen den beauftragten Stand inventarisieren; A0-R1 bis A0-R4 als Ausgangsbefunde übernehmen und die fehlenden Nachweise dokumentieren (`06-umsetzung.md:7`, `06-umsetzung.md:21–25`).
2. Erst nach A0 und gesonderter Paketfreigabe A1 mit Registry, Schemas, Fehlern, Berechtigungsmodell und minimaler HTTP-/MCP-Contract-Harness (`06-umsetzung.md:8`, `06-umsetzung.md:53`).
3. Bei Widerspruch zu Datenverlust, Vertragsbruch, Kosten oder erweiterten Rechten den betroffenen Pfad stoppen und Entscheidung einholen (`README.md:22`).

## 6 · Auflösung und Geltung

Die Befunde 1–5 bleiben historische Preflight-Feststellungen. Ihre normative Auflösung steht in [09 · Übergabevertrag](09-handoff-contract.md): R1–R4 in Abschnitt 2, offene Entscheidungen in Abschnitt 3, fachliche Operationsverträge in Abschnitt 4, Gesamtauftrag und Blockadepfade in Abschnitten 1/5. Die frühere Forderung nach gesonderter Beauftragung jedes einzelnen Pakets wird durch einen ausdrücklich erteilten Gesamtauftrag mit Paketgates ersetzt. Keine Freigabe zur Implementierung durch dieses Dokument. Alle tatsächlichen Nachweise bleiben NOT_RUN/BLOCKED, bis die zuständigen Pakete sie erbringen.
