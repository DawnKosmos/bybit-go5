# Denkstufen · Wie aus Ansagen dieser Testplan wurde

Datum: 2026-12-30 · Branch `dev/provider-adapters` @ `a3425d3`
Zweck: Jede Denkstufe dieser Arbeitsfolge einzeln festhalten — Auslöser (Sebastians Ansage), Entscheidung, Ergebnisartefakt, verbliebene Einschränkung. Nichts wird nachträglich zusammengezogen.

## Denkstufe 1 — Stand vor jeder Änderung

- **Ansage:** „wir sind in bytly 5 ich benötige einen stand und wie du hier jetzt weiter machen würdest aus deiner sicht"
- **Deutung:** STT-normalisiert `bytly 5` → `bybit-go5` (`/home/antonm/Projects/bybit-go5`). Reine Leselage, keine Änderung.
- **Festgestellt:** Branch `dev/provider-adapters` sauber/synchron, HEAD `a3425d3`; Frischläufe `go test ./...` PASS, `go vet` PASS, `npm test` 46/46 PASS; offen nur Live-Abnahme (`NOT_RUN`, CloudFront-403) und als `blocked`/`access_required` geführte Provider.
- **Entscheidung:** Keine Reparatur am Fremdstand; erst Stand + Fortschreibungspfad anbieten.
- **Artefakt:** Chat-Stand vom 30.12. (keine Datei).

## Denkstufe 2 — Die Steuerungsfrage (MCP = Dashboard?)

- **Ansage:** „im grunde solltest du ja jetzt in der lage sein A: unsere suite via mcp komplett genau so steuern zu können wie ich via dashboard, vllt sogar ein bisschen besser xD B: auch das dashboard selbst. gehe es jetzt mal taktisch logisch durch! erstelle einen plan alle funktionen via mcp und dann auch via dashboard zu testen und festzuhalten was geht und was nicht! mach es viel mehr an all den wünschen fest die ich in den ganzen sessions bisher geäußert habe … ziehst … nur meine ganzen ansagen aus den sessions … aggregierst … und das dann auch unserem aktuellen projekt … entgegenstellst!"
- **Entscheidung:** Wunschquelle = nur Sebastians User-Nachrichten aus den Projekt-Primärsessions (42 Nachrichten, 4 Sessions); Agentenprodukte (`docs/round-one|two`) nur als Ist-Beschreibung. Behauptung A/B wird **nicht** vorab bestätigt, sondern als Testfrage mit Stufe 0 („Transport-Wahrheit") zuerst geprüft.
- **Kernbefund (vorweg):** Eine echte MCP-Brücke (stdio/Unix-Socket/JSON-RPC) existiert nicht; `transport/mcp.go` ist eine In-Process-Brücke über denselben `Dispatch`, der Kommentar verweist auf eine „hardened" Brücke als Zukunft. Die 41 Operationen sind über Dispatch/HTTP erreichbar, 13 davon nur programmgesteuert.
- **Artefakt:** `docs/round-two/mcp-dashboard-steuerung-testplan-2026-12-30.md` (Wunschregister W01–W16, Inventar, Gap-Matrix, Stufen 0–6).

## Denkstufe 3 — Alle Stufendaten separat

- **Ansage:** „gib mir alle stufendaten seperat"
- **Entscheidung:** Jede Stufe bekommt eigene Testdaten-IDs, eigene Erwartung und eigenes Evidenzfeld; Übergaben zwischen Stufen nur über benannte IDs (Snapshot/Artifact/Job), keine geteilte Fixture-Vermischung. Stufen: 0 Transport-Wahrheit, 1 Dispatch-Gruppen 1a–1f, 2 Dashboard je Ansicht, 3 Parität, 4 Persistenz, 5 Negativ/Härtung, 6 Live.
- **Artefakt:** Testplan-Abschnitt 3; Chat-Tabelle vom 30.12.

## Denkstufe 4 — Kern ist Start/One, nicht Round-Two

- **Ansagen:** „rount two ist ja schon two kann also nicht main sein" / „one oder start oder so ist der kern meinst du nicht?"
- **Entscheidung:** **Ja.** Kern = Start/One = die eine Dispatch-Schicht. `round-two` ist Doku-Runde 2, nicht Main/Kern; die Ablage im Ordner `docs/round-two/` ist nur Ablageort der laufenden Runde. Stufen 0/1 im Testplan entsprechend als `START/ONE` bzw. `ONE/KERN` umbenannt.
- **Artefakt:** Begriffsklärung im Testplan (Kopf + Stufentitel).

## Denkstufe 5 — Alles getrennt festhalten, Einschränkungen aufheben, tests fahren

- **Ansage:** „halte alles bis hier hin fest auch die daten der einzelnen denk stufen hier also auch was du aus den sessions extrahiert hattest nur meine ganzen ansagen, etc alles jeweil noch in eine eigene file! sauber unter docs oder so! dann schreibst du einen plan was jetzt noch alles zu machen ist damit du mir jetzt nicht diese einschränkungen erklären hättest müssen! dann machst du die ganzen tests die du bis hier hin alle machen kannst! full active go!"
- **Entscheidung:** Ablage unter `docs/steuerung/`, je Thema eine eigene Datei (diese Datei, Session-Extrakt, Aufhebungsplan, Testlauf-Evidence). Danach alle ausführbaren Stufen-Tests; nicht ausführbares bleibt als ehrliches `BLOCKED`/`NOT_RUN`/`MANUELL` stehen.
- **Artefakte:**
  - `docs/steuerung/2026-12-30-session-ansagen-sebastian.md` — nur Ansagen, wortlauttreu
  - `docs/steuerung/2026-12-30-plan-restriktionen-aufheben.md` — Plan gegen jede erklärte Einschränkung
  - `docs/steuerung/2026-12-30-testlauf-ergebnisse.md` — Evidence je Stufe/Datensatz

## Verbliebene Einschränkungen nach Denkstufe 5 (wurden erklärt, sollen durch den Aufhebungsplan verschwinden)

| # | Einschränkung (erklärt am 30.12.) | Aufhebungsplan |
|---|---|---|
| E1 | Kein externer MCP-Endpunkt; „via MCP steuern" nur als In-Process-Brücke im Go-Test-Rig | `plan-restriktionen-aufheben.md` R1–R3 |
| E2 | Optische Dashboard-Prüfung nur manuell, kein Browser-Harness | R4 |
| E3 | Live-Abnahme `NOT_RUN` (CloudFront-403, kein GO für Live) | R5 |
| E4 | 13 Operationen ohne Dashboard-Eintrag (`NICHT_IN_UI`) | R6 (Entscheid: UI nachziehen oder MCP-only dokumentieren) |
| E5 | FRED/Hydromancer/Dukascopy ohne Zugang/Vertrag nur `access_required`/`blocked` | R5/R7 |

## Korrektur 2026-12-30 (Sebastian) — falsch verstandener Testauftrag

- **Was ich getan habe:** Go-Unit-/Paket-Tests (`go test ./...`, `npm test`) und einen Start-Screenshot als „alle Tests" gewertet.
- **Was Sebastian meinte:** „Ich habe nicht gemeint, du sollst alle Code-Tests laufen lassen, sondern du sollst selber **via MCP alle Funktionen in Echtzeit testen**. Vorher sollst du einen Plan machen, was aufgrund der ganzen Sachen, die in den Plänen stehen, **was der MVP können soll** (nicht MCPs aus der Luft greifen). Und du sollst ihn dann zur Laufzeit alles ausprobieren. Und dasselbe sollst du auch **via Webbrowser im Dashboard** machen."
- **STT-Normalisierung:** „Webpause" → Webbrowser / Web-Oberfläche; „Nicht MCPs, was der MVP können soll" → Sollkatalog aus den Plänen zuerst als **MVP-Fähigkeit**, daraus erst die MCP-Bedienung ableiten.
- **Korrigiertes Vorgehen:** eigener Plan `docs/steuerung/2026-12-30-live-testplan-mcp-und-browser.md`: (1) Soll-MVP aus allen Plänen + Ansagen, (2) echter MCP-Client-Lauf gegen laufenden Server in Echtzeit, (3) echter Browser-Lauf durch Dashboard in Echtzeit, je mit Beleg. Bestehende Code-Tests bleiben Ergänzung, **nicht** Ersatz.
- **WHY:** Ein grünes `go test` beweist nicht, dass ein Mensch oder Agent die Oberfläche zur Laufzeit wirklich bedienen kann; genau diese Lücke sollte der Auftrag schließen.

## Denkstufe 6 — Localhost-only festgeschrieben (Sebastian, 30.12.)

- **Ansage:** „Wenn ich hier unser Go-Zeug im Browser laufen haben will, dann möchte ich das auf Localhost und zwar so, dass da niemand rankommt."
- **Entscheidung:** Verbindliche Betriebsvorgabe, **keine externe Veröffentlichung** des Go-Dienstes, Dashboards oder eines künftigen MCP-Endpunkts. Kein Code nötig — `validateLoopbackAddr` (`main.go:40–61`) + `TestValidateLoopbackAddr` + `start-dashboard.sh` setzen das bereits fail-closed um; laufender Prozess lauscht nur `127.0.0.1:8787`.
- **Artefakte:** `docs/localhost-only-vorgabe.md` (kanonisch), Verweis in `docs/round-two/01-architektur.md`.
- **WHY:** Die Vorgabe war bisher nur implizit in Codetests und Audit-Katalog verstreut; Sebastian will sie ausdrücklich festgeschrieben haben, damit ein späterer Aufbau nicht versehentlich „nach außen" interprets wird.
