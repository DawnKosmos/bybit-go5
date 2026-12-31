# A0 · Baseline- und Inventurprotokoll (dev/data-monster)

Stand: 25. Dezember 2026. Basis: lokaler Branch `dev/data-monster` bei `23b8425` (Planset per Fast-forward von `origin/dev/data-monster` `45f8eda` übernommen; Code-Diff gegen `origin/dev/data-monster` = 0 Dateien). Vertrag: `06-umsetzung.md` A0, `09-handoff-contract.md` §2. Dieses Protokoll ist der A0-Nachweis, **keine** grüne Endabnahme: A0 gilt als abgearbeitet, wenn alle Prüfpunkte inklusive belegter Blocker erfasst sind (`09`:18).

## 1 · Root-Inventur (statisch, unverändert)

| Bestand | Beleg | Feststellung |
|---|---|---|
| Modul | `go.mod:1-3` | `github.com/DawnKosmos/bybit-go5`, `go 1.19`; nicht umbenennen (`01-architektur.md:7`). |
| Client | `client_*.go` (17 Dateien), `client_market.go:60`, `:82` | 196 `*Client`-Methoden; Einstiegspunkte `GetMarketInstrumentsInfoSpot`, `GetMarketKline` vorhanden. README-Beispiel `GetKline` ist keine Vertragsgrundlage (`01`:26). |
| Modelle | `models/*.go` (22 Dateien) | 406 exportierte Struct-Typen; `GetMarketKlineResponse.List [][]string` (`models/market.go:252`). |
| Generator | `cmd/bybitgen/main.go:90`, `Makefile:25` | `make generate` vorhanden, **nicht** Teil der Baseline (`09` R4); keine generierten Dateien für A0 angerührt. |
| Beispiel | `example/main.go:15`, `:24` | Nutzt `TESTURL` + `GetMarketKline`; Build gegen Baseline OK, Ausführung ist ein Live-Aufruf und daher kein Offline-Nachweis. |
| Doku-Quelle | `.gitmodules:2`, Gitlink `e2e33c3707e95acc13d594b074c1e7d43bca5564` | Eingecheckter Pin unverändert; lokaler Checkout vorhanden, keine Aktualisierung (`09` R2). |

## 2 · Dependency-Gate (A0-Teil nach 01)

| Feld | Wert / Befund |
|---|---|
| Zielplattform | `linux/amd64` (lokale Entwicklung; Zielplattform-Nachweise der Pakete A2/A3/A6/A8 bleiben Paket-Gates) |
| Toolchain | `go1.27.5 linux/amd64`, user-space via mise gepinnt; Root-Modul deklariert `go 1.19` |
| Offline-Build | `GOPROXY=off go build ./...` → **OK**; alle vier Modul-Zips im Cache (`go-querystring v1.1.0`, `uuid v1.3.0`, `compress v1.10.3`, `websocket v1.8.7`) |
| Lizenzen (aus `LICENSE`-Dateien im Cache gelesen) | `go-querystring`, `uuid`, `compress`: BSD-artige Redistributionsbedingungen; `nhooyr.io/websocket`: MIT |
| Neue Abhängigkeiten | **keine** in A0; SQLite/Parquet/DuckDB/Webstack erst in ihren Paket-Gates (`01` F13) |

**WHY Toolchain > go.mod-Richtlinie:** `go 1.19` ist die Kompatibilitätsuntergrenze des Root-Moduls; gebaut wird mit der installierten gepinnten Toolchain. Ein Anheben der `go`-Direktive im Root ist kein A0-Schritt (Root-Diff leer).

## 3 · Baseline-Prüfung und Safe-Test-Allowlist (R1)

| Prüfung | Ergebnis | Einordnung |
|---|---|---|
| `make check` (`go vet ./...` + `go build ./...`, `Makefile:29`) | **FAIL** (Exit 2) | Vorbestehender Defekt, keine Regression: `vet: ./account_test.go:15:17: c.GetWalletBalance undefined`. Aktuelle Methode: `GetAccountWalletBalance` (`client_account.go:72`). Root bleibt unverändert (`09` R4). |
| `go build ./...` (offline) | **OK** | E8a-Teilbeleg Root-Bestandsschutz. |
| `go vet` aller Unterpakete ohne Root-Testpaket | **OK** | Keine eigenen Befunde. |
| Root-Tests `TestGetAccount`, `TestClient_GetKline`, `TestAuthentification` | **ausgeschlossen → NOT_RUN** | Live-Ziele (`URL`/`TESTURL`), `api_key_live.txt`-Lektüre (`authentification_test.go:12`), echter `PlaceOrder` (`:26`). Kein pauschaler Root-Testlauf (`09` R1). |
| `ws/socket_test.go:12` `TestPing` | **ausgeschlossen → NOT_RUN** | Verbindet Live-WebSocket (`TestNet: false`, `ws/socket_test.go:16-20`). |

**Safe-Test-Allowlist (positiv freigegeben): leer.** Es existiert kein belegbar nebenwirkungsfreier eingecheckter Test; neue Module nutzen nur lokale Testserver/In-Memory-Ports (`09` R1). Wo kein Safe-Test belegbar ist: `NOT_RUN` für Root-Tests, Build/vet separat (`09` R1).

## 4 · Capture-Probe (lokal, kein Netz)

Lokaler `httptest`-Server + begrenzender `RoundTripper` um den injizierbaren `*http.Client` (`client.go:33`, `:84`, `:137`); Scratch-Probe außerhalb des Repos, kein Root-Code geändert.

| Fall | Ergebnis | Beleg |
|---|---|---|
| 200 mit unbekannten Feldern (`brandNewField`, `unknownTop`) | **PASS** | Capture enthält Status 200 und die exakten Entity-Bytes **vor** `json.Unmarshal` (`client.go:95`); typisierte Dekodierung von `GetMarketKline` liefert den erwarteten Bar-Wert. |
| 429 mit Provider-`retCode` | **PASS** | Fehlerantwort verbatim im Capture (Status 429); Root-Client meldet den typisierten Fehler (`too many visits`). |

**Entscheid (01 F2):** Der separate öffentliche HTTP-Adapter entfällt; der Root-Client lässt sich über seinen injizierbaren `http.Client` vollständig erfassen. Zu beachten im Adapter (A3): `GET` wertet HTTP ≥ 400 nicht aus (`client.go:84-95`, nur `POST :143`) — Status/Haeder/Decode sind im Capture-Layer getrennt zu führen; `isDebug`-Type-Assert (`client.go:96`, `:154`) wird im Dienst nicht aktiviert.

## 5 · CSV-Verbraucher und Quellen (R2/R3)

- **CSV:** `grep -rni csv --include="*.go" .` → 0 Treffer; Verbraucher liegt extern. Legacy-Profil bleibt deaktiviert, **E8b = BLOCKED**; neue Profile (new-csv/Parquet) unabhängig davon (`09` R3). Resume-/Byte-Vergleich erst mit externer Referenz.
- **Bybit-Inventory-Quelle:** Gitlink-Pin `e2e33c3…` dokumentiert; A3 nutzt exakt diese Revision. Fehlende Quellenanteile → Inventar unvollständig, keine Schätzung (`09` R2). **Live-Status: NOT_RUN** (keine Netzfreigabe in A0).

## 6 · Status je Teil (getrennt offline/live/extern)

| Teil | Status | Grund |
|---|---|---|
| Root-Bestandsschutz (E8a) | `FAIL` (Baseline-Defekt, kein PASS) | `make check` rot wegen `account_test.go:15`; Build OK. Defekt ist Ausgangsfehler, wird in A0 nicht repariert. |
| Legacy-Verbraucher (E8b) | `BLOCKED` | Externer Verbraucher/Referenzdatei fehlt (R3). |
| Dashboard/Leistung (E8c) | `NOT_RUN` | A8-Paket. |
| Capture-Grundlage (R2-Nachweis) | `PASS` (offline) | Lokale Probe §4; keine Live-Aussage. |
| Live-Proben A3/A4/B1/B2 | `NOT_RUN` | Keine Netzfreigabe. |

## 7 · Offene Punkte für A1

1. Registry/Schemas mechanisch aus `03` + `09` §4 materialisieren; negative/positive Fixtures je Operation (`09`:61).
2. ID-/Zeit-/Dezimalregeln aus `02` als `domain`-Vertrag; `@`-Belege (Parquet DECIMAL-Prüfung) erst A3.
3. Akteurs-/Rechtemodell nur simuliert; echte `delete_confirm`-Fähigkeit bleibt ohne getrennte OS-Identität gesperrt (`09` §3).
4. Der veraltete `account_test.go`-Aufruf bleibt Root-Bestand; Korrektur nur in einem gesonderten, ausdrücklichen Auftrag.
