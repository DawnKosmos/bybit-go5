# Testlauf-Evidence · Alle ausführbaren Stufen vom 30.12.2026

Branch `dev/provider-adapters`, Basis `a3425d3`, Doku-Commit `e91fa0b`. Logs lokal unter `/tmp/opencode/bybit-tests/` (nicht im Repo). Kein Produktivcode geändert; keine Provider-Anfrage ausgelöst; Server für Stufe 2 nur auf Loopback mit temporärem Datenverzeichnis.

## Ergebnis je Stufe

| Stufe | Datensatz | Ergebnis | Belege |
|---|---|---|---|
| 0 START/ONE | `T0-*` | **BLOCKED** (externer MCP-Server existiert nicht) / Bridge vorhanden | grep: kein stdio/Socket/JSON-RPC-Code, nur Kommentar `transport/mcp.go:11`; `MCPBridge`+`CallChecked` vorhanden; HTTP `POST /api/v1/{op}`; 41 Ops in `operations.go` |
| 1 ONE/KERN | `S1a` Inventar | **PASS** | `go test ./...`: `providers/*`, `app`, `domain` ok; Registry-/E2E-Tests (bybit/binance/binance-us) grün |
| 1 | `S1b` Abruf | **PASS** | `app`-Paket grün (Worker-/Plan-/Profil-Resume-Tests) |
| 1 | `S1c` Analyse | **PASS** | `app`-Paket grün (Quality/Profile/Compare/Chart/Indicator-Tests) |
| 1 | `S1d` Export/Rezepte | **PASS** | `app`-Paket grün (Curate/Export/Recipe/Artifact-Tests) |
| 1 | `S1e` Verwaltung | **PASS** | `app`-Paket grün (A7/Audit/Delete-Tests) |
| 1 | `S1f` Profil/Infokarte | **PASS** | gezielt: `go test ./app/ -run 'TestProfile\|TestWriteBarsParquetEmpty'` ok (6,3 s); leerer Katalog, Resume, kein Budget-LIMIT |
| 2 Dashboard | `S2-*` (Startansicht) | **PASS mit Befund** | `npm test` 46/46 PASS; `npm run build` PASS; Server `127.0.0.1:18787` `/ui/` HTTP 200, Titel „Marketdata · Lokale Arbeitsfläche"; Chromium-Screenshots 1400 px + 800 px: 9 Ansichten, dynamische Providerwahl (binance), Inspektor, Jobleiste sichtbar. **Befund:** bei 800 px clippt die Quellen-Zeile horizontal („Instrument f…" abgeschnitten, Statuszeile läuft aus dem Container) — UI-Befund zu W07, nicht behoben (nur Tests beauftragt). Klickstrecke je Ansicht: **MANUELL/NOT_RUN** (nur Startansicht fotografiert, keine weiteren Ansichten angeklickt) |
| 3 Parität | `S3-*` | **PASS** | gezielt: `TestA7AllOperationsParityHTTPMCP` PASS, `TestA7SecurityHeadersAndSizeCeilings` PASS, `TestRequestBodyValidation` PASS (`transport`-Paket ok) |
| 4 Persistenz | `S4-*` | **PASS** (über Pakettests) | `storage`- und `app`-Paket grün inkl. Resume-/Empty-Page-/Recover-Tests; kein separater manueller Restart-Lauf in dieser Runde |
| 5 Negativ/Härtung | `S5-*` | **PASS** (über Pakettests) | `transport` grün (Security-Headers, Size-Ceilings, Request-Validierung, Panic→`503 STORAGE_BLOCKED`); Rechte-/Validierungs-Tests in `app` grün |
| 6 Live | `S6-*` | **NOT_RUN** | kein Live-GO, kein Egress-Nachweis in dieser Runde; bekannter Blocker CloudFront-403 bleibt |

## Gesamtläufe

- `go test ./... -count=1` (marketdata): alle Pakete PASS **außer** `acceptance` mit genau einem Fehlschlag: `TestE8aRootBuildAndExamples` meldete `root working tree not clean: ?? docs/steuerung/` — Ursache waren die in dieser Runde neu angelegten, noch uncommitteten Doku-Dateien, **keine Code-Regression**.
- Nach dem Doku-Commit `e91fa0b`: gezielter Nachlauf `go test ./acceptance/ -run TestE8a -count=1` → **PASS** (0,65 s), Arbeitsbaum sauber.
- `go vet ./...`: PASS (exit 0, keine Ausgabe).
- `npm test`: 46/46 PASS. `npm run build`: PASS; `dist` unverändert (keine Diff im Arbeitsbaum nach dem Build).

## Ehrliche Restlücken dieser Runde

1. Stufe 2 ist nur für die Startansicht fotografiert; die Klickstrecke der übrigen 8 Ansichten + Infokarte ist nicht gefahren (→ R4 Browser-Harness im Aufhebungsplan).
2. Stufe 4 wurde über die bestehenden Pakettests belegt, nicht über einen frischen manuellen Restart-mit-Abbruch-Lauf.
3. Externer MCP-Client bleibt BLOCKED, bis R1–R3 gebaut sind; Live bleibt NOT_RUN bis Sebastians GO + Egress (R5).
