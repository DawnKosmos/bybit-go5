# Plan · Einschränkungen aufheben, damit nichts mehr erklärt werden muss

Datum: 2026-12-30 · Branch `dev/provider-adapters` @ `a3425d3` · Status: **Plan (noch nicht beauftragt)**
Ausgangslage: Denkstufen-Datei, Tabelle „Verbliebene Einschränkungen" E1–E5. Ziel pro Punkt: Aus `BLOCKED`/`NOT_RUN`/`MANUELL` wird ein ausführbarer, belegbarer Zustand — oder es bleibt mit Grund und nächstem Schritt stehen (nie stillschweigend grün).

## R1 · Echter MCP-Server über stdio (hebt E1)

- **Ist:** `transport.MCPBridge` (In-Process, gleicher `Dispatch`), `CallChecked` in `transport/harden.go`; kein Server-Prozess, kein `tools/list`, kein JSON-RPC.
- **Zu bauen:** schlanker MCP-Server in `marketdata/cmd/marketdata-mcp` (stdio, Zeilen-JSON-RPC), `tools/list` wird mechanisch aus `app.operationCatalog()` erzeugt (Name = operationId, `inputSchema` aus den `FieldSpec`s, Beschreibung aus Paket/Right) — keine zweite, handgepflegte Tool-Liste.
- **Verträge:** Jede Tool-Antwort ist die bestehende `Envelope`/`CallResult`-Form; Fehler kommen als fachliches Fehlerobjekt (`code/field/retryable`), identisch zu HTTP (Paritäts-Test Stufe 3 bleibt der Maßstab). Actor/Rechte kommen aus der Server-Konfiguration (Env, keine Secrets im Repo), `CallChecked`-Prüfungen bleiben vorgeschaltet.
- **Abnahme:** Externer MCP-Client (Test-Rig) ruft `tools/list` (41 Tools) und je eine Operation aus jeder Gruppe 1a–1f; Ergebnis-IDs/Hashes gleich dem HTTP-Aufruf mit denselben Parametern.
- **Grenzen:** Kein Netz beim Start über den Server selbst; Providerzugriff bleibt Sache der Dispatch-Schicht und ihrer Gates.

## R2 · MCP über Unix-Socket als Alternative (hebt E1, optional)

- Nur wenn stdio im Zielbetrieb nicht passt: gleicher Server-Code hinter Unix-Socket-Transport, dieselbe `tools/list`-Generierung, dieselbe Paritäts-Abnahme wie R1. Kein zweiter Vertrag.

## R3 · MCP-Client-Nachweis im Repo (hebt E1 dauerhaft)

- **Zu bauen:** ein reproduzierbares Client-Test-Rig (Go-Test, der den Server als Prozess startet, `initialize`/`tools/list`/`tools/call` fährt und die 41er-Parität gegen HTTP zählt), gespeist aus den Stufendaten `S3-paritaet-a/b/c` des Testplans.
- **Abnahme:** `go test ./transport/... -run MCPServer` grün; Rig darf keine Provider-Anfrage auslösen (Fixture-Provider).

## R4 · Browser-Harness für die optische Dashboard-Prüfung (hebt E2)

- **Ist:** Dashboard funktional per Tests geprüft; Gestalt/Breitenverhalten (W07/W08) nur Sichtprüfung.
- **Zu bauen:** skriptgesteuerter Headless-Browserlauf (Playwright/Chromium, falls im Repo-Umfeld verfügbar — sonst als `MANUELL` dokumentiert statt gefälscht): Server-Loopback-Start, Screenshots je Ansicht in zwei Fensterbreiten, DOM-Asserts (Infokarte: Kalender ohne Spinner (`+/-`-Steuerung nicht vorhanden), Provider-Select oben, Start/Ende in eigenen Zeilen), Netzwerkliste je Klick auf die gerufene Operation.
- **Abnahme:** Screenshot-Artefakte + Assert-Ergebnis je Ansicht (`S2-*`); Ergebnis bleibt als Browserlauf gekennzeichnet.

## R5 · Live-Gates je Provider (hebt E3/E5, nur mit Sebastians GO)

- **Reihenfolge:** Bybit (ein Symbol/Zeitraum, PT1M) → Binance.US → FRED (nur mit Env-Key) ; Hydromancer/Dukascopy erst nach geklärtem Vertrag/Kosten (Primärquelle + Kosten-Opt-in, keine erfundene Dependency).
- **Voraussetzung Egress:** funktionierendes Auslands-Egress (CloudFront-403 ist der belegte Ist-Blocker); Live-Ergebnis je Capability als `liveStatus PASS/FAIL` mit Zeitstempel und redigierter Fehlerursache.
- **Abnahme:** `capabilities_list` zeigt `liveStatus` mit Evidenz-ID; ohne GO bleibt alles bei `NOT_RUN`.

## R6 · Die 13 UI-losen Operationen entscheiden (hebt E4)

- **Inventar:** `catalog_list`, `lineage_get`, `discovery_refresh`, `availability_probe`, `sample_get`, `export_preview`, `delete_confirm`, `audit_list`, `maintenance_report`, `recipe_get`, `recipe_run`, `recipe_result_get` (+ `export_preview` als Vorschau zum vorhandenen Exportstart).
- **Entscheid je Op (Sebastian):** (a) UI-Eintrag in der passenden Ansicht (z. B. `audit_list` in Verwaltung/Wartung, `discovery_refresh`/`availability_probe` in Quellen, `delete_confirm` als Bestätigungsdialog nach `delete_preview`), oder (b) ausdrücklich **MCP-only** lassen und in der Quellen-Ansicht als „nur programmgesteuert" kennzeichnen.
- **Abnahme:** Keine Op mehr im Zustand „existiert, aber unerklärt unsichtbar"; Dashboard-Abdeckungstabelle im Testplan ist dann vollständig D oder dokumentiert MCP-only.

## R7 · Zugangsmodell vervollständigen (hebt E5)

- Env-Namen je Provider sind bereits im Inventar (`authEnvNames`, nur Namen). Zu tun, wenn Sebastian Keys bereitstellt: FRED-Key → `access_required` wird `ready`, Live-Probe nach R5; Hydromancer/Dukascopy bleiben `blocked` mit konkreter fehlender Spezifikation, bis Primärquellen Vertrag + Kosten belegen. Keine Keys im Repo, keine Kontaktaufnahme zu kostenpflichtigen Diensten ohne eigenes GO.

## Umsetzungsreihenfolge und Gates

1. **R1 → R3** (MCP-Server + Client-Rig) — größter Hebel: danach ist „via MCP steuern" wörtlich wahr und Stufe 3 wird zum externen Client-Test.
2. **R6** (Entscheid + ggf. UI-Einträge) — klein, aber danach ist die Dashboard-Abdeckung lückenlos erklärt.
3. **R4** (Browser-Harness) — macht W07/W08/W09 wiederholbar.
4. **R5/R7** (Live) — erst mit GO und funktionierendem Egress; unabhängig von R1–R4.

Je Schritt: kleinster fehlschlagender Akzeptanztest zuerst, dann Pfad bauen, Negativfall prüfen, `go test ./...` + `go vet ./...` + `npm test`/`npm run build` grün, lokaler Commit je Schritt (Push/Merge bleibt Sebastians). Kein Schritt ändert den Dispatch-Kern; R1/R2 sind reine Transport-Aufbauten auf `CallChecked`.
