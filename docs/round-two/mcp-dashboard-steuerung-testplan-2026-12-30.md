# Steuerungstestplan · MCP-Parität und Dashboard-Funktionen

Datum: 2026-12-30 · Branch `dev/provider-adapters` @ `a3425d3` · Status: **Plan, noch nicht ausgeführt**
Frage aus der Session: Kann die Suite via MCP genauso (oder besser) gesteuert werden wie via Dashboard — und kann der Maintainer auch das Dashboard selbst steuern/testen? Geprüft wird jede Funktion einzeln, **alle Stufendaten separat** (jede Stufe hat eigene Testdaten, eigene Erwartung, eigenes Evidenzfeld; kein Vermischen über Stufen hinweg).

**Begriffsklärung (Sebastian, 30.12.):** Der **Kern ist Start/One** — die eine Dispatch-Schicht (`app.Service.Dispatch`), auf der MCP-Bridge und HTTP/Dashboard gleichermaßen aufsetzen. `round-two` ist nur die zweite Doku-/Arbeitsrunde und **kann nicht Main/Kern sein**; diese Datei liegt nur deshalb im Ordner `docs/round-two/`, weil dort die Abnahme-Dokumente des laufenden Branches liegen. Maßgeblich für die Stufen ist daher: **Start/One = Kern-Dispatch**, darauf bauen Dashboard (Stufe 2) und Parität/Persistenz auf.

## 0 · Methode und Quellen (ehrlich)

- **Wunschquelle sind ausschließlich Sebastians eigene Äußerungen** aus den OpenCode-Sessions zu diesem Projekt, nicht die Arbeitsergebnisse der Agenten. Ausgewertet: `ses_d548251a…` (Round-Two-Hauptlauf, 25./29.12.), `ses_d3d480b7…` (Dashboard-/Härtungsrunde, 29.12., inkl. des von Sebastian eingebrachten Audit-Katalogs), `ses_d3bfd0e5…` (Infokarte/Provider, 29.–30.12.), `ses_d3c8eb85…` (Provider-Adapter-Auftrag, 29.12.) — 42 User-Nachrichten, Subagenten-Prompts und Agententexte ausgeschlossen, keine Secrets übernommen.
- Die `docs/round-one/*`- und `docs/round-two/*`-Texte sind **Agentenprodukte** und gelten hier nur als Ist-Beschreibung, nicht als Wunschquelle.
- **Ist-Quelle:** Code/Fronte `marketdata/app/operations.go` (41 Operationen), `marketdata/transport/{mcp,http,harden}.go`, `marketdata/dashboard/src/**`, plus die Frischläufe vom 30.12. (`go test ./...` PASS, `go vet` PASS, `npm test` 46/46 PASS).

## 1 · Wunschregister (nur Sebastians Ansagen, dedupliziert)

| ID | Wunsch (sinngemäß aus seinen Äußerungen) | Quelle |
|---|---|---|
| W01 | **Volle Steuerbarkeit:** alles, was ich im Dashboard auslöse, muss auch programmgesteuert auslösbar sein — Download ausdrücklich eingeschlossen („ich brauche auf jeden Fall einen Download-Button, deswegen haben wir das Ganze ja"). | 29.12. 20:20/20:26 |
| W02 | **Zusammengehörende Auswahl:** Provider, Instrument, Capability und Zeitraum gehören in **einer** Auswahl zusammen; Backend lädt als Paket, Datensätze werden später abgeleitet — keine verstreuten Einzelklicks. | 29.12. 20:26 |
| W03 | **Download muss für mich funktionieren** — nicht nur vorhanden sein, sondern im Dashboard real auslösbar und im Bestand sichtbar. | 29.12. 17:00–17:03 |
| W04 | **Sichtbarer Bestand:** „wir haben schon daten im bestand?" — nach einem Lade lauf muss der Bestand (Menge/Zeitraum) prüfbar sein, nicht nur ein Jobstatus. | 29.12. 16:58 |
| W05 | **2-Monate-Ladelauf als Praxisprobe:** ein realer Datensatz über ~2 Monate, Instrument/Markt egal. | 29.12. 17:00 |
| W06 | **Jobliste korrekt:** die Jobliste muss die Daten so anzeigen, dass man sie darin ansehen kann (Fehlerbild 29.12. 17:03, Screenshot). | 29.12. 17:03 |
| W07 | **Dashboard-Gestalt:** Provider-Auswahl oben im obersten Container; danach eigene Zeilen für Start und Ende (Datum); bei voller Fensterbreite darf die Gestaltung nicht zerlegen. | 29.12. 11:48 |
| W08 | **Kalenderauswahl behalten** (Jahr/Monat/Tag wählbar), aber **Plus/Minus-Steps für Zahlen entfernen** — die Datumsauswahl ersetzt die Spinner. | 29.12. 11:48 |
| W09 | **Agent soll sich das Dashboard wirklich ansehen können** (optisch/Browser), nicht nur HTML lesen; Server/Dashboard vom Agenten startbar. | 29.12. 11:34/11:44 |
| W10 | **Erst Sammlung + Validierung/Spiegelung, dann bauen:** Ansage einsammeln, gegen Code/Browser spiegeln, nichts in falsche Richtung entwickeln oder kaputt machen. | 29.12. 11:48 |
| W11 | **Provider-Vielfalt im Dashboard:** nicht nur Bybit wählbar; alle recherchierten Provider als Adapter bereitstellen (später: auch Binance.US „der Vollständigkeit halber"). | 29.12. 21:15; 30.12. 00:31 |
| W12 | **Fehler ehrlich und verständlich sichtbar:** `PROVIDER_DOWN`/403 im Dashboard ist ein Ist-Fehler, der erklärt gehört (VPN/Land), nicht verschluckt. | 30.12. 00:03/00:11 |
| W13 | **Kein Netz/Key nötig für Abnahme:** fremde Zutaten (Keys, Kosten, externe Erledigungen) werden intern als erledigt geführt und gesammelt nachgeholt; Standardtests ohne Internet/Keys/Orders. | 29.12. 21:15; Audit-Katalog 29.12. |
| W14 | **Härtungskatalog als Abnahme:** Loopback-only-Bindung, CSRF-Token statt Default, Race-feste Subscriptions (keine Locks über Netzwerk), sichtbare Job-/Persistierungsfehler, atomare Audit-Persistenz, strikte Request-Validierung, getrennte Modulprüfungen, CI ohne Credentials. | Audit-Katalog 29.12. (P0/P1/P2, DoD) |
| W15 | **Arbeitsweise:** Todo vor Arbeit, Active-Go ohne Stopp ohne echten Grund, Commit + Tests nach jeder Runde, **modularisieren statt kürzen** (300-Zeilen-Grenze durch Zerlegung, nie durch Weglassen), Coding-Best-Practice-Skill. | 25.12. 05:37–06:11; 29.12. 23:55–23:59 |
| W16 | **Plan-Treue:** bei Problemen stoppen und melden; fertige Pläne widerspruchsfrei halten; Branch-Disziplin (vom Top-Branch `dev/data-monster` seriell weiter, kein Fan-Out). | 25.12. 05:56/06:10; 29.12. 21:15 |

## 2 · Ist-Inventar (Stage-0-Befund, vor jedem Test festzuhalten)

### 2.1 Der MCP-Weg existiert nur als In-Process-Brücke — das ist die zentrale Antwort auf Frage A

- `marketdata/transport/mcp.go`: `MCPBridge` ruft **denselben** `Service.Dispatch` wie HTTP. Kommentar wörtlich: *„The real stdio bridge over the Unix socket is hardened in A7"* — eine echte MCP-Server-Brücke (stdio/Unix-Socket/JSON-RPC) **existiert im Code nicht** (kein Treffer in `cmd/`, kein Socket, kein JSON-RPC).
- `CallChecked` (`transport/harden.go`) ist die gehärtete Variante der Brücke.
- Vertragstests belegen die Parität auf Dispatch-Ebene: `transport/a7_test.go` prüft alle **41 Operationen** HTTP vs. MCP mit **demselben fachlichen Fehlerobjekt** bei ungültigen Parametern; `transport/contract_test.go` und `acceptance/rig_test.go` fahren die Brücke als Test-Rig.
- **Folge für die Behauptung „via MCP steuern wie via Dashboard":** Heute kann ein externer MCP-Client die Suite **nicht** erreichen — es gibt keinen MCP-Endpunkt. Erreichbar ist nur: (a) Go-Test-Rig über `MCPBridge`, (b) HTTP `POST /api/v1/{operation}` (diese eine Route bedienen sowohl Dashboard als auch jeder HTTP-Client). „Ein bisschen besser" ist nur in einem Sinn heute wahr: 13 der 41 Operationen sind **MCP-only** (s. u.) und im Dashboard gar nicht vorhanden.

### 2.2 Alle 41 Operationen (`app/operations.go`) und Dashboard-Abdeckung

Legende: **D** = im Dashboard direkt aufgerufen · **–** = kein UI-Eintrag (nur Dispatch/MCP/HTTP)

| # | Operation | Right | Paket | Dashboard |
|---|---|---|---|---|
| 1 | `capabilities_list` | read | A1 | D (Header/Providerwahl) |
| 2 | `instruments_list` | read | A3 | D |
| 3 | `fields_list` | read | A3 | D (Infokarte Feldbelegung) |
| 4 | `coverage_get` | read | A3 | D |
| 5 | `catalog_list` | read | A2 | – |
| 6 | `lineage_get` | read | A2 | – |
| 7 | `discovery_refresh` | probe | A4 | – |
| 8 | `availability_probe` | probe | A4 | – |
| 9 | `fetch_plan` | plan | A4 | D |
| 10 | `fetch_start` | fetch | A4 | D |
| 11 | `jobs_list` | read | A4 | D |
| 12 | `job_get` | read | A4 | D |
| 13 | `job_pause` | control | A4 | D |
| 14 | `job_resume` | control | A4 | D |
| 15 | `job_cancel` | control | A4 | D |
| 16 | `quality_get` | read | A5 | D (Infokarte) |
| 17 | `profile_get` | read | A6 | D |
| 18 | `compare_get` | read | A6 | D |
| 19 | `sample_get` | sample | A5 | – |
| 20 | `chart_get` | read | A6 | D |
| 21 | `indicator_get` | read | A6 | D |
| 22 | `curate_preview` | plan | A6 | D |
| 23 | `export_preview` | plan | A6 | – (Exportstart D, Vorschau fehlt) |
| 24 | `curate_start` | curate | A6 | D |
| 25 | `export_start` | export | A6 | D |
| 26 | `artifact_get` | read | A2 | D |
| 27 | `snapshots_list` | read | A2 | D (Infokarte-Modell) |
| 28 | `artifact_download` | read | A2 | D |
| 29 | `profile_stock_get` | read | A2 | D (Infokarte-Balken) |
| 30 | `profile_load` | fetch | A2 | D (zwei Ladeaktionen) |
| 31 | `storage_get` | read | A3 | D (Bestand-Ansicht) |
| 32 | `delete_preview` | plan | A7 | D |
| 33 | `delete_confirm` | delete | A7 | – |
| 34 | `maintenance_get` | diagnose | A3 | D (Wartung) |
| 35 | `audit_list` | diagnose | A7 | – |
| 36 | `maintenance_report` | report | A3 | – |
| 37 | `recipe_preview` | plan | A6 | D |
| 38 | `recipe_save` | compute | A6 | D |
| 39 | `recipe_get` | read | A6 | – |
| 40 | `recipe_run` | compute | A6 | – |
| 41 | `recipe_result_get` | read | A6 | – |

**Dashboard-Oberfläche:** 9 Ansichten (`Quellen und Märkte`, `Abdeckung und Abruf`, `Jobs`, `Bestand und Qualität`, `Analyse und Metadaten`, `Chart`, `Kuration und Dataset`, `Verwaltung`, `Wartung`) + Infokarte (Bestandsbalken, Feldbelegung, zwei Ladeaktionen, Download). Das Dashboard spricht ausschließlich `POST /api/v1/{operation}` (`src/api.ts`), mit CSRF-Header und Session-Bearer, keine eigene Geschäftslogik.

### 2.3 Gap-Matrix: Wunsch → Ist → Teststufe

| Wunsch | Ist (Beleg) | Stufe |
|---|---|---|
| W01 Steuerbarkeit inkl. Download | Dispatch-Parität HTTP=MCP belegt (`a7_test`); **kein MCP-Server**; Download nur HTTP/Dashboard | 0, 1, 3 |
| W02 Eine Auswahl (Provider/Instrument/Zeitraum) | Infokarte bindet Auswahl an `profile_stock_get`+`profile_load`; klassische Trennung in Ansichten bleibt | 2 |
| W03 Download funktioniert | `artifact_download` D; Browser-Beleg im Abnahmedokument (30.12.) | 2, 4 |
| W04 Bestand sichtbar | `profile_stock_get`/`storage_get` D; leere Seite erzeugt Katalog (HEAD `a3425d3`) | 1, 2, 4 |
| W05 2-Monate-Lauf | Offline durch Resume-/Budget-Tests belegt (108 Seiten); **Live-Lauf NOT_RUN** | 6 |
| W06 Jobliste ansehbar | `jobs_list`/`job_get` D; Anzeigequalität nur per Browser-Prüfung belegbar | 2 |
| W07/W08 Gestalt/Kalender | Code vorhanden (Infokarte); Fensterbreiten-Verhalten nur optisch prüfbar | 2 (Browser) |
| W09 Agent sieht Dashboard | Server startbar, `/ui/`-Bundle geprüft (Abnahmedok.); **optische Prüfung (Breite, Screenshot) ist kein Automatismus** | 2 |
| W10 Spiegelung vor Bau | Dieser Plan + Abnahme-Dokumente; Prozessregel, kein Code-Test | 0 |
| W11 Provider-Vielfalt | Registry: bybit/binance/binance-us nutzbar, fred `access_required`, hydromancer/dukascopy `blocked` sichtbar | 1, 2, 6 |
| W12 Fehler sichtbar | Panic→`503 STORAGE_BLOCKED` (HEAD); Provider-403 als Envelope-Fehler (`PROVIDER_DOWN`) | 5, 6 |
| W13 Offline-Abnahme | Gesamte Suite läuft ohne Netz/Keys (Frischlauf PASS) | 1–5 |
| W14 Härtungskatalog | `harden.go`, `request_validation_test.go`, Panic-Test vorhanden; Race/CI-Abschnitte der DoD im Branch-Stand nicht als CI-Datei nachgewiesen | 5 |
| W15 Arbeitsweise | Prozessregel (Skills/Todo/Active-Go), kein Produkt-Test | — |
| W16 Plan-/Branch-Treue | Serial-Top-Branch `dev/provider-adapters`, sauber, synchron | 0 |

## 3 · Testplan — alle Stufendaten separat

Jede Stufe ist **eigenständig** ausführbar und hält eigene Daten fest. Übergaben zwischen Stufen nur über benannte IDs (Snapshot-/Artifact-/Job-ID), nie über geteilte Fixture-Zustände.

### Stufe 0 = START/ONE · Kern-Transport-Wahrheit (Bevor irgendetwas „MCP" heißt)

- **Stufendaten 0:** `T0-mcp-server-suche.txt` (grep nach stdio/Socket/JSON-RPC in `cmd/`+`marketdata/transport/`), `T0-endpunkte.txt` (HTTP-Routen aus `http.go`), Git-Stand (`branch/status/log -1`).
- **Schritte:** 1) Suchbeleg erzeugen. 2) Festhalten: externer MCP-Endpunkt **vorhanden/nicht vorhanden**. 3) Falls nicht vorhanden: Stufen 1/3 laufen als Dispatch-Parität; externer MCP-Client-Test wird als `BLOCKED (kein Server)` geführt, nicht als PASS.
- **Erwartet:** ehrliche Klassifikation, kein stillschweigendes Ersetzen durch HTTP.
- **Evidenz:** ☐ `BLOCKED`/`PASS` + Belegpfad: ______

### Stufe 1 = ONE/KERN · MCP-/Dispatch-Steuerung, Operationsgruppen (getrennte Datensätze je Gruppe)

Gemeinsame Basisdaten (nur für diese Stufe): lokales Test-Rig mit Fixture-Provider (kein Netz), Actor mit allen Rights, Actor nur `read`, Actor nur `plan`.
Getrennte Datensätze: `S1a-inventar`, `S1b-abruf`, `S1c-analyse`, `S1d-export-rezepte`, `S1e-admin`, `S1f-profil`.

| Gruppe | Daten | Operationen | Kernasserts |
|---|---|---|---|
| 1a Inventar | `S1a`: Fixture-Katalog (bybit/binance/binance-us/fred/hydromancer/dukascopy), 5 Instrumente | `capabilities_list`, `instruments_list`, `fields_list`, `coverage_get`, `catalog_list`, `lineage_get` | Filter `providerId/market/family` vor Paging; `accessStatus`/`disabledReason` korrekt; fremde Capability → `FORBIDDEN`/`INVALID_INPUT` |
| 1b Abruf | `S1b`: Serie PT1M, 2 Monate Fixture-Bars, Provider-Seiten à 200 min | `discovery_refresh`, `availability_probe`, `fetch_plan`, `fetch_start`, `jobs_list`, `job_get`, `job_pause`, `job_resume`, `job_cancel` | PlanHash bindet Parameter; Doppelstart-Idempotenz; Pause nach Seitenpublikation → Resume holt nur Rest; Cancel aus jedem Zustand sichtbar |
| 1c Analyse | `S1c`: bestätigter Snapshot aus `S1b`-Artefakt (eigene Kopie) | `quality_get`, `profile_get`, `compare_get`, `sample_get`, `chart_get`, `indicator_get` | Gleiche Masken wie Dashboard (Stufe 3); SMA-Warm-up-Semantik; Sample-Grenze |
| 1d Export/Rezepte | `S1d`: Snapshot `S1c`, Profile `parquet`+`new-csv` | `curate_preview/start`, `export_preview/start`, `recipe_preview/save/get/run`, `recipe_result_get`, `artifact_get`, `artifact_download`, `snapshots_list` | Vorschau≠Start (PlanHash); Download-Bytes = Katalog-Artefakt; Rezept-Versionierung |
| 1e Verwaltung | `S1e`: eigenes Wegwerf-Artefakt, Audit-Log mit 3 Einträgen | `delete_preview`, `delete_confirm`, `audit_list`, `maintenance_get`, `maintenance_report`, `storage_get` | Löschen ohne Vorschau/Version schlägt fehl; Audit zeigt jede Mutation; Bericht nur mit Evidence-IDs |
| 1f Profil/Infokarte | `S1f`: A=10/B=6/C=0-Zielmengen (Testbestand), leere Provider-Seite | `profile_stock_get`, `profile_load` (`missing`/`full`) | `0`≠`""`≠fehlende Spalte≠`unavailable`; leere Seite erzeugt Katalog, Folgelauf ohne Duplikate; Doppelstart gesperrt; kein Budget-Parameter mehr |

- **Ausführung:** bevorzugt als benannte Go-Tests im Rig (`go test ./... -run <Gruppe> -count=1 -v`); jede Op-Ergebniszeile mit Op-ID, Right, Status wird in `S1<gruppe>-ergebnisse.txt` festgehalten.
- **Erwartet je Op:** Envelope `status`, Ergebnis-IDs, Fehlercode bei Negativvariante (Stufe 5).
- **Evidenz:** ☐ je Gruppe PASS/FAIL/BLOCKED + Logpfad.

### Stufe 2 · Dashboard-Steuerung (Browser-/UI-Ebene, je Ansicht eigener Datensatz)

Basisdaten (nur Stufe 2): lokaler Server, Loopback, frischer Datenbestand `S2-basis` (Fixture-Seed), Browser mit Optik-Prüfung (W09).

| Ansicht | Stufendaten | Zu prüfende Funktion |
|---|---|---|
| Quellen und Märkte | `S2-quellen` | Provider dynamisch aus `capabilities_list` (kein hartkodiertes Bybit), Wechsel setzt Auswahl zurück, `blocked`-Grund sichtbar |
| Abdeckung und Abruf | `S2-abruf` | W02/W05: Provider+Instrument+Zeitraum in einer Auswahl → Plan → Start → Fortschritt bis `succeeded` |
| Jobs | `S2-jobs` | W06: Liste zeigt Jobinhalt (Serie/Zeitraum/Status), Pause/Resume/Cancel greifen sichtbar |
| Bestand und Qualität | `S2-bestand` | W04: Menge/Zeiträume/Feldbelegung lesbar; `storage_get` stimmt mit Katalog überein |
| Analyse und Metadaten | `S2-analyse` | Qualität/Profil/Vergleich/Sample auf bestätigtem Snapshot |
| Chart | `S2-chart` | Chart + Indikator SMA(20), Warm-up-Lücke sichtbar, kein falsches Null |
| Kuration und Dataset | `S2-kuration` | Vorschau→Start, Export, Download-Button (W01/W03) |
| Verwaltung | `S2-admin` | Löschvorschau; (Bestätigung `delete_confirm` ist MCP-only → hier `nicht in UI vorhanden` vermerken) |
| Wartung | `S2-wartung` | `maintenance_get` sichtbar; Berichtserstellung UI-seitig nicht vorhanden vermerken |
| Infokarte | `S2-infokarte` | W02/W04/W07/W08: eine Auswahl, Bestandsbalken, Feldliste mit Turnover-Default, Kalender ohne Spinner, „Fehlende laden“/„Vollständig laden“, Fortschritt, Nachladen des Zielstands; **Breitenprobe klein/voll** (Screenshot-Beleg), verspätete Antwort zum alten Schlüssel wird verworfen |

- **Evidenz je Ansicht:** ☐ Status + Screenshot-/DOM-Beleg + die tatsächlich gerufene Operation (Netzwerkliste). Nicht vorhandene UI-Funktionen werden als `NICHT_IN_UI` vermerkt, nicht als FAIL der Stufe 1.
- **Grenze:** Optische Prüfung (W09) ist manuell/agenten-geführt; automatisiert wird nur DOM/Netzwerk geprüft. Das Ergebnis bleibt als `MANUELL_PASS` gekennzeichnet.

### Stufe 3 · Parität MCP/Dispatch ↔ HTTP/Dashboard (eigene Datensätze, keine Wiederverwendung aus Stufe 1/2)

- **Stufendaten 3:** `S3-paritaet-a` (read-Op mit Normalparametern), `S3-paritaet-b` (plan+start-Paar), `S3-paritaet-c` (ungültige Parameter je Op).
- **Schritte:** identische Aufrufe einmal über `MCPBridge`/`CallChecked`, einmal über `POST /api/v1/{op}`; Envelope (`status`, Fehlercode/-feld, Ergebnis-IDs/Hashes) zeilenweise vergleichen.
- **Erwartet:** 41/41 gleiche fachliche Antwort; Abweichungen sind FAIL mit Op-ID.
- **Evidenz (bestehender Belegtyp):** `transport/a7_test.go` (41 Ops) — Frischlauf in dieser Stufe erneut erzeugen: ☐ PASS/FAIL.

### Stufe 4 · Persistenz, Reload und Wiederaufnahme (eigene Datenbestände)

- **Stufendaten 4:** `S4-restart` (gebuchte Publikationen + laufender Job), `S4-crash` (Abbruch nach 2/3 Seiten), `S4-leer` (leere Provider-Seite + Folgelauf).
- **Schritte:** Server/Store neu öffnen → `profile_stock_get`/`storage_get`/`jobs_list` lesen; unterbrochener Job wird als `failed·interrupted` sichtbar; Fortsetzung holt exakt die Restseiten; Download nach Reload bytegleich.
- **Evidenz:** ☐ Vorher/Nachher-Bestandszahlen + Jobzustände.

### Stufe 5 · Negativ-, Rechte- und Härtungsfälle (getrennt von allen Positivdaten)

- **Stufendaten 5:** `S5-rechte` (Actor je Right einzeln, Actor ohne Rights), `S5-validierung` (fehlende Pflichtfelder je Op, falsche Typen, Extra-JSON, Übergröße), `S5-transport` (fremde Bindung/Wildcard, CSRF fehlt/falsch, unbekannte Operation, falsche Methode), `S5-anbieter` (403-HTML als Providerantwort, Timeout, 429).
- **Erwartet (W12/W14):** kein stilles Schlucken — sichtbarer Fehlercode (`FORBIDDEN`, `INVALID_INPUT`, `RATE_LIMITED`, `PROVIDER_DOWN`, `STORAGE_BLOCKED`), kein Netzversuch bei `access_required`, keine Mutation ohne Audit.
- **Evidenz:** ☐ je Datensatz PASS/FAIL + Fehlercode-Liste.

### Stufe 6 · Live-Probe (optional, nur mit eigenem GO — Standard `NOT_RUN`)

- **Stufendaten 6:** `S6-live-bybit` (ein Symbol, ein Zeitraum, PT1M), ggf. `S6-live-fred` (nur mit Env-Key von Sebastian), `S6-live-binance-us`.
- **Voraussetzung:** ausdrückliche Freigabe + funktionierendes Egress-Land (403/CloudFront ist der bekannte Ist-Blocker, W12). Ohne Freigabe bleibt die Stufe `NOT_RUN` — das ist ein gültiges Ergebnis, kein FAIL.

## 4 · Durchführungsreihenfolge und Abnahmeregeln

1. **Stufe 0 = START/ONE (Kern)** zuerst — sie entscheidet, was „via MCP steuern" heute überhaupt bedeutet.
2. **Stufe 1 = ONE/KERN** (Gruppen 1a–1f) — Gruppenergebnisse separat festhalten; eine rote Gruppe blockiert nur ihre Nachfolger (`1b`-Ergebnis ist Eingabe für `1c/1d`-Datenkopien).
3. **Stufe 3** direkt nach Stufe 1 — Parität ist der Beweis für die Behauptung aus der Session.
4. **Stufe 2** — Dashboard gegen die in Stufe 1/3 belegten IDs; UI-Lücken (`NICHT_IN_UI`, 13 Ops) ausdrücklich vermerken statt nachträglich zu bauen.
5. **Stufe 4, 5** — Persistenz und Negativ/Härtung separat.
6. **Stufe 6** nur auf gesondertes GO.

Abnahmeregeln: PASS nur mit Beleg (Befehl + Ergebniszeile oder Screenshot), `NOT_RUN`/`BLOCKED` bleiben sichtbar stehen, kein Op gilt durch Bestandstests als bewiesen, wenn sein eigener Fall nicht lief. Änderungen an Code sind **nicht** Teil dieses Plans — gefundene Fehler werden als Befund mit Stufe und Op-ID eingetragen und erst nach Sebastians GO behoben.

## 5 · Antworten auf die Ausgangsfragen (Stand vor Ausführung)

- **A — „via MCP steuern wie im Dashboard, vielleicht besser":** Auf Dispatch-Ebene **ja** (41 Operationen, **eine** fachliche Grenze = Kern Start/One, Parität getestet; 13 Ops sind sogar nur programmgesteuert erreichbar). Als **externer MCP-Client nein** — es gibt keinen MCP-Server-Endpunkt (Stufe 0/Start). Der ehrliche Satz lautet: *steuerbar wie im Dashboard über dieselbe Dispatch-Schicht, aber ein MCP-Client kann sie heute nicht erreichen.*
- **B — „auch das Dashboard selbst steuern":** **Funktional ja** (Server startbar, alle 9 Ansichten + Infokarte über HTTP bedienbar, Abnahmelauf mit Browser-Beleg liegt vor), **optisch nur manuell** (Breiten-/Gestaltprüfung W07/W08 ist Sichtprüfung, kein Automatismus). Stufe 2 macht daraus je Ansicht einen eigenen, belegten Datensatz.
