# Plan: Download-Flow + Instrument-Infokarte (bybit-go5 marketdata)

Datum: 2026-12-29 · Branch: `dev/data-monster` · Status: **Plan, noch kein GO zur Umsetzung**
Repo-Ort: `docs/round-two/download-infokarte-plan.md` (kanonisch).
Auftraggeber-Intent (Sebastian, 2026-12-29, STT sinngemäß bereinigt) ist in §1 wörtlich festgehalten; §8–§10 machen ihn entscheidbar und testbar.

---

## 1. Intent (was Sebastian will, unverändert)

1. Instrument auswählen, Zeitraum auswählen, herunterladen.
2. Beim Herunterladen landen die Tick- und/oder Candle-Daten im Parquet-Katalog des
   Datenmonsters. Liegen Daten für einen Zeitraum schon im Katalog, werden sie **nicht
   erneut** geladen — es sei denn, es gibt Probleme (Lücken/Fehler).
3. In der Infokarte wird sichtbar: welcher Zeitraum geladen werden soll, ob für diesen
   Zeitraum Daten schon vorliegen — Balken: **rot = fehlt, grün = vorhanden** — plus eine
   Anzeigeliste mit allen Informationen.
4. Die Infokarte gehört in die Instrumentliste: Der Instrument-Name ist heute ein Knopf,
   der das Instrument auswählt. Künftig öffnet derselbe Knopf die Infokarte (Register),
   in der alles passiert. **Es ist immer nur eine Infokarte offen** (auf/zu in der Liste,
   kein Download-Button in jeder Zeile).
5. Die Infokarte ist mehr als eine kleine Karte: Instrument-Informationen (was ist das
   Instrument, Status, Besonderheiten beim Handel, z. B. warum ein Feld wie Volumen bei
   manchen Instrumenten nie mitgeliefert wird), Zeiteinstellung und Download-Aktion.
   Die Zeiteinstellung wandert von der Kopfzeile in die Infokarte; **oben bleibt nur der
   Provider**.
6. Im Browser werden jetzt nur die **Metadaten** gebraucht (Anzeige, Bestand, Zustand).
   Es muss tatsächlich heruntergeladen werden können, und es muss **absehbar** sein,
   dass die Daten heruntergeladen sind (grüner Bestand = Beleg). Der Chart ist eine
   andere Registerkarte und wird später behandelt.
7. Spätere Verbesserungen (nicht Teil des ersten Baus): Instrumentliste untergliedern
   (z. B. Krypto/Forex/Aktien statt einer Liste A–Z) und die Infokarte um mehr
   Instrument-Wissen anreichern.

## 2. Begriffe — die eine Stelle, an der „Download“ sonst missverstanden wird

| Begriff im Plan | Bedeutung | Richtung |
|---|---|---|
| **In den Katalog laden** | Fehlt-Bereich vom Provider holen, als Parquet im Datenmonster speichern | Provider → Datenmonster |
| **Datei herunterladen** | Vorhandene Daten aus dem Katalog als Datei (CSV/Parquet) an den Browser geben | Datenmonster → Browser-Datei |
| **Bestand** | Was im gewählten Zeitraum schon im Katalog liegt (Anzeige grün/rot) | Anzeige aus Metadaten |
| **Snapshot** | Eingefrorener Datenstand (Manifest der Parquet-Objekte) zum Abruf-Zeitpunkt; der Datei-Export pinnt genau diesen Stand, damit „dieselbe Anfrage = dieselbe Datei“ gilt | Backend-intern, in der Karte als „Datenstand“ sichtbar |

Merksatz für die UI: Zwei klar beschriftete Aktionen, nie ein undeutlicher
Download-Button: **„Fehlende Daten laden“** und **„Datei herunterladen“**.

## 3. Ist-Stand (aus dem Code belegt, 2026-12-29)

- Auswahl-State global: `Selection{providerId, capabilityId, seriesId, snapshotId,
  rangeStart/End, timeAxis, raster}` (`dashboard/src/api.ts`, `App.tsx`).
  `snapshotId` wird von der UI **nie** gesetzt (nur Deep-Link) — der Datei-Export ist
  aus der heutigen UI gar nicht erreichbar.
- Kopfzeile: Provider-Select (Fixwert `bybit`) + Inspektor + `UtcRangePicker`
  (nur Datum, Uhrzeit fix). Instrumentwahl sitzt in „Quellen und Märkte“
  (`Sources.tsx`): Capability-Select, Suche, Liste; Klick auf Symbol setzt `seriesId`.
- **Laden (Provider → Katalog) existiert:** `fetch_plan`/`fetch_start` (Modi
  history/backfill/live, Budget, Plan mit Hash), Worker holt seitenweise, speichert
  Parquet-Bars in den CAS + Metadaten/Manifeste in SQLite, neue Snapshot-ID pro Chunk
  (`snap_<job>_<chunkStart>`). `coverage_get` liefert pro Serie/Fenster Lücken.
  Die Coverage-Ansicht (`CoverageView`) nutzt das schon; die wiederverwendete Logik ist
  vorhanden, nur sitzt sie nicht in der Instrumentkarte.
- **Datei-Export existiert im Backend:** `export_preview` (pinnt Snapshot+Range+Felder,
  liefert Zeilen/Bytes/`qualityDecision`) → `export_start` (Job, rendert, CAS-Artefakt,
  `artifactHash`). Profile: `new-csv`, `parquet`, `ml-parquet`; `legacy-csv` gesperrt.
  Felder heute: openTime/seriesId + open/high/low/close/volume/turnover.
- **Lücken:** (a) kein Endpunkt gibt Artefakt-Bytes an den Browser
  (`artifact_get` = nur Metadaten); (b) keine `snapshots_list`-Op (UI kann Stand zur
  Serie nicht finden); (c) `instruments_list` ruft immer den Spot-Adapter (Live-Call,
  liefert nur symbol/status/version, `listingEpoch` leer) — keine Kategorie/Marktart
  pro Instrument, daher ist Untergliederung der Liste aus heutigen Daten nicht möglich;
  (d) Tick/Trade-Daten: **Adapter kann sie** (bybit REST+WS, B1-Proben PASS), aber
  **Pipeline/Export sind Bars-only** (Worker `PublishBarsPage`, Export liest nur Bars).
- Datasets ableiten existiert: `curate_preview/start` (Reihenfolge Schritte,
  Vorschau, explizites Publizieren) — bleibt unverändert, ist nicht Teil dieses Plans.

## 4. Zielbild (UX, verbindlich)

```
Kopfzeile:  [Provider ▾ bybit]        ← sonst nichts
Hauptbereich „Quellen und Märkte“:
  [Capability ▾] [Suche: Instrument filtern____]
  ┌ BTCUSDT ............ bedient ┐   ← Klick auf Name öffnet Infokarte
  ├ ETHUSDT ... (zu)            ┤
  └ EURUSD  ... (zu)            ┘

Infokarte (immer nur eine offen, ersetzt die Zeile nach Aufklappen):
  BTCUSDT · instr_spot_BTCUSDT · Status: bedient · Version 1
  Capability: bybit.spot.bars.pt1m · Datenstand: snap_… (Zeit) · Felder: OHLCV(+Umsatz)

  Zeitraum:  [Start-Datum] [Ende-Datum exkl.]        (UtcRangePicker, hierher umgezogen)

  Bestand im Zeitraum:  [██████ grün ██████][██ rot ██][████ grün ████]
    Vorhanden: 1.240 Slots · Fehlt: 180 Slots · Lücken: 12.01. 03:00–05:12, …
    Feld-Präsenz: volume vorhanden · turnover vorhanden … (fehlend ⇒ Grund anzeigen)

  [Fehlende Daten laden]            ← nur Lücken; aktiv wenn rot vorhanden
  Plan: 180 Slots · Anfragen ≤ N · Bytes ≤ M   [Start]  → Status: läuft/fertig/Fehler

  Datei: Profil [new-csv▾] Felder [open high low close volume]
  [Vorschau] Zeilen 1.420 · ≈ 180 KB · Qualität: pass
  [Datei herunterladen]             ← erst bei Qualität=pass; lädt die echte Datei
```

Regeln: Auswahländerung (Zeitraum/Instrument/Profil/Felder) verwirft Vorschau und
Plan sofort (Stale-Schutz); Buttons sind während eines Laufs gesperrt; nach Lade-Ende
wird der Bestand neu gelesen (nur bestätigte Slots werden grün);
Fehlermeldungen erscheinen in der Karte (kein stiller Zustand).

### 4.1 Verbindliche Regeln für Bestand und Export

- Die Karte arbeitet mit genau einer Serie aus Provider, Capability und Instrument.
  Die Spot-Liste darf keine Auswahl für eine andere Marktart begründen. Bei fehlender
  Zuordnung den Grund anzeigen und beide Aktionen sperren.
- Alle Schritte verwenden dasselbe UTC-Fenster [Start, Ende) im Raster der Serie.
  Ende muss nach Start liegen. Unbekannter Bestand (laufende Abfrage oder Fehler)
  erhält weder Rot noch Grün. Erst bestätigte Lücken oder als fehlerhaft erkannte
  Slots sind rot und nachladbar. Auch ein leerer Katalog erlaubt den Erstabruf
  ohne Snapshot. Vor dem Abruf inzwischen gefüllte Lücken auslassen oder neu planen.
- Nach Erfolg, Abbruch oder Fehler Bestand und Stände neu lesen. Bereits gespeicherte
  Abschnitte zählen weiter. Verspätete Antworten dürfen eine geänderte Auswahl
  auch nach Schließen und Wiederöffnen der Karte nicht überschreiben.
- Der Balken zeigt den aktuellen Katalog. Die Dateivorschau bezieht sich auf den
  ausgewählten Datenstand. „Neuester Stand“ umfasst alle zu diesem Stand gültigen
  Abschnitte im Fenster. Bei abschnittsweisen Snapshots die zugehörigen IDs gemeinsam
  pinnen. Jeder erwartete Slot muss genau einmal enthalten sein. Bei Lücken oder
  uneindeutigen Überschneidungen den Export mit Grund sperren. Ältere Stände
  niemals mit späteren Abschnitten ergänzen. Standwechsel verwirft die Vorschau.
- Felddefinition und tatsächliche Belegung getrennt anzeigen. Fehlt ein Nachweis
  für Belegung oder Ursache, „unbekannt“ anzeigen. Ein gesetzter Wert 0 zählt als vorhanden.
- Vorschau und Start verwenden dieselben Snapshot-IDs, Felder, Profil und Zeitgrenzen.
  Erst nach erfolgreichem Abschluss des zugehörigen Exportjobs dessen Artefakt abrufen.
  Vor dem Speichern den Hash der dekodierten Bytes mit dem Exportergebnis vergleichen.

## 5. Datenfluss (Ende-zu-Ende)

1. Provider-Adapter (bybit) liefert Kline-Seiten → Worker → Parquet-CAS + SQLite
   (Manifeste/Snapshots, `bar_objects`). Roh-Belege werden immer mitgespeichert.
2. Bestand/Metadaten für die Karte: `coverage_get{seriesIds, range}` (Lücken),
   `fields_list` (Feld-Präsenz), neu `snapshots_list{seriesId}` (Stände, neueste zuerst).
3. Laden: `fetch_plan{seriesIds, range, mode, budget}` (berechnet nur Fehlendes ein,
   weist Bereits-Vorhandenes als Ausschluss aus) → Anzeige Plan → `fetch_start`
   → Job läuft → danach Bestand neu lesen (grün/rot aktuell).
4. Datei: `export_preview{snapshotIds, profile, range, fieldIds, recipe:{}}`
   (server-seitig Qualität/Zeilen/Bytes) → `export_start{planId, planHash,
   idempotencyKey}` → CAS-Artefakt (`artifactHash`) → neu `artifact_download`
   liefert Base64+Dateiname+SHA-256 → Browser `fetch→Base64 dekodieren→Blob→<a download>` (CSRF-Header
   geht nur so), Dateiname z. B. `bybit_spot_BTCUSDT_2026-01-01_2026-01-02_new-csv.csv`.

## 6. Umsetzung in Phasen

- **Phase 1 — Backend, zwei neue Read-Ops** (klein, additiv):
  `snapshots_list{seriesId}` (Stände zur Serie, aus `manifests`+`bar_objects`) und
  `artifact_download{artifactId}` (Bytes aus CAS `GetBytes`, Dateiname gemäß §5.4, SHA-256; Rechte-Gate `read` wie alle Ops). Go-Tests: Rechte,
  Nicht-gefunden, Byte-Roundtrip, Feld-/Profil-Fehler bleiben sichtbar.
  *Gate:* marketdata `go test ./...` grün, neue Tests rot→grün belegt.
- **Phase 2 — Infokarte als Arbeitsfläche** (Frontend, der eigentliche Bau):
  `SourcesView`: Instrument-Knopf öffnet/schließt die Karte (nur eine offen; Auswahl =
  `seriesId` setzen wie heute); Inhalt nach §4 (Metadaten aus bestehenden Ops,
  `UtcRangePicker` aus der Kopfzeile hierher, Kopfzeile = nur Provider);
  Bestand-Balken (grün/rot aus `coverage_get`-Slots/Lücken) + Feld-Präsenz
  (`fields_list`; fehlendes Feld mit Grund, z. B. „volume: vom Provider für dieses
  Instrument nicht geliefert“ als Datenfakt, kein erfundener Text);
  Snapshot-Auflösung: automatisch neuester Stand zur Serie, in der Karte sichtbar,
  bei mehreren Dropdown (§7-Entscheid unten, Standard: Auto+Dropdown).
  *Gate:* `npm run build` (typecheck+vite) grün, `dist` neu gebaut.
- **Phase 3 — Laden + Datei in der Karte verdrahten** (Frontend):
  „Fehlende Daten laden“ nutzt `fetch_plan/fetch_start` wie heute in der
  Coverage-Ansicht (Budget-Anzeige, Ausschlüsse „schon vorhanden“ sichtbar —
  kein Doppel-Laden; bei erneutem Klick nach Fehler nur Rest); „Datei herunterladen“
  als Kette Vorschau→Start→`artifact_download`→Blob mit Dateinamen (§5.4),
  Qualitäts-Gate `pass` als Freigabe, Stale-Regel §4.
  *Gate:* Live-Handtest gegen laufenden Server: laden (rot→grün), Datei öffnen
  (Zeilen/Spalten plausibel), Verzeichnis `objects/` enthält Hash aus der Antwort.
- **Phase 4 — später, eigenes GO:** Tick-Pipeline (Trades speichern+exportieren;
  Adapter kann es, Pipeline muss gebaut werden), Instrument-Kategorien
  (Adapter-Metadaten um Kategorie/Basis/Zitat erweitern ⇒ Listen-Gruppierung),
  Chart-Anbindung. Bewusst ausgeklammert, damit Phase 1–3 sauber bleiben.

## 7. Entscheidungen mit empfohlenem Standard (GO = Übernahme, Widerspruch = anderer Standard)

1. Snapshot: **automatisch neuester Stand + sichtbar + Dropdown bei mehreren**
   (transparent; ältere Stände bleiben erreichbar).
2. Bytes-Weg: **Op `artifact_download` mit Base64** (passt zu In-Memory-CAS; Bars sind
   MB-Größe). Streaming-Endpunkt erst, wenn Tick-Exporte groß werden (Phase 4).
3. Zwei Aktionen statt einem Button (§2): „Fehlende Daten laden“ (Provider→Katalog)
   und „Datei herunterladen“ (Katalog→Datei). Ein kontextwechselnder Einzelbutton
   wäre undeutlicher.
4. Felder im Dateiexport: Default OHLCV (+openTime/seriesId), Auswahl per
   Checkboxen aus `fields_list` — kein Freitext.
5. Zeitraum in der Karte ersetzt den Kopfzeilen-Picker (eine Wahrheit:
   `sel.rangeStart/End`); andere Ansichten (Chart/Analyse/Kuration) lesen denselben
   State weiter.

## 8. Akzeptanzkriterien (messbar)

- Instrument wählen ⇒ genau eine Infokarte offen; schließen möglich; Kopfzeile hat
  nur Provider. Der Inspektor bleibt außerhalb der Kopfzeile erreichbar.
- Zeitraum in der Karte ändern ⇒ Bestand-Balken, Vorschau und Lade-Plan werden
  verworfen/neu gelesen; kein alter Stand wird exportiert/geladen (Plan-Hash-Gate).
- Bestand: grün = vorhandene Slots, rot = Lücken im Fenster; Zahlen
  (vorhanden/fehlt) und Lückenliste stimmen mit `coverage_get` überein.
- „Fehlende Daten laden“ bei vollem Bestand: Plan weist alles als vorhanden aus,
  **kein** Provider-Abruf; bei Lücken: nur Fehlendes wird geladen, danach nur bei vollständiger Deckung durchgehend grün.
- „Datei herunterladen“: nur bei `qualityDecision=pass`; erzeugte Datei enthält
  exakt Zeitraum+Felder der Karte; Dateiname enthält Serie/Zeitraum/Profil;
  SHA-256 der Datei = `artifactHash` aus `export_start`.
- Fehler (Provider down, Qualität fail, Datei fehlt) sind in der Karte sichtbar —
  kein stiller Erfolg, kein Download falscher oder unvollständiger Daten.
- Abnahme über zwei getrennt geladene Abschnitte mit einer Lücke dazwischen.
  Nur die Lücke nachladen. Der aktuelle Export enthält alle drei Abschnitte ohne
  doppelte Grenzzeilen und ohne Slot am exklusiven Ende. Ein älterer unvollständiger
  Stand bleibt für dieses Fenster gesperrt, auch bei grünem Katalog.
- Teilabbruch und Kartenwechsel testen. Nur Restlücken erneut laden, verspätete
  Ergebnisse ignorieren. Bei abweichendem Hash keine Datei speichern.
- Tests: marketdata Go-Suite grün inkl. neuer Op-Tests; Frontend-Build grün;
  `git status` nach Testlauf sauber (keine Test-Artefakte im Repo).
- Commit(s) lokal auf `dev/data-monster`; Push/Merge bleibt bei Sebastian.

## 9. Nicht-Ziele (bewusst draußen)

Kein Tick-Export, keine Kategorien-Gruppierung, keine Chart-Änderung, keine
`legacy-csv`-Freigabe, keine Änderung an Curate/Recipe-Verträgen, kein neuer
Provider, keine Auth-Änderung (Loopback+CSRF bleibt), keine Backend-Umbenennung
der bestehenden Ops.

## 10. Risiken / Stolpersteine

- `instruments_list` ist heute ein Live-Provider-Call (Limit 1000, Spot-only):
  Listen-Verhalten bei linear/inverse muss Phase 2 sichtbar machen (Capability-Überschrift
  ehrlich: „spot“), echte Multi-Kategorie-Listen gehören zu Phase 4.
- Große Zeiträume × 1m-Bars: Budget-Grenzen aus `fetch_plan` anzeigen, nie still
  kappen; Datei-Export zeigt Bytes *vor* dem Start (Vorschau).
- `listingEpoch` ist im Spot-Mapping leer ⇒ Infokarte zeigt „Listing: unbekannt“ statt
  zu erfinden, bis Phase 4 das Mapping füllt.

## 11. Nachtrag 2026-12-29 (Sebastian-Entscheidungen, umgesetzt)

Reihenfolge ist fest und modular (jeder Schritt einzeln, sauber getrennt):

1. **Immer zuerst ins Parquet aggregieren.** Provider-Daten landen als
   Parquet-Bars im Katalog (CAS); „Fehlende Daten laden“ füllt nur Lücken.
   Die Bestandsanzeige/Balken oben in der Infokarte zeigt, was im
   gewählten Zeitraum bereits vorhanden ist (grün/rot aus `coverage_get`).
2. **Im Katalog speichern.** Der Export legt ein Artefakt im Katalog ab
   (`export_start` + `artifact_get`-Beleg: Hash + Bytes). Standard-Profil
   ist **`parquet`** (`storage.WriteBarsParquet`, Snappy-spaltenförmig,
   exakte Dezimalwerte). Entscheidung Parquet vs. ML-Parquet: im
   Export rendern beide Profile über denselben Bars-Writer; das echte
   ML-Parquet (`storage.WriteMLParquet`) ist das Schema für
   ML-Datensätze (Features/Label/Split aus `compute.MLExample`), kein
   Bar-Speicherformat — daher kein Standard für Bars. **`new-csv`
   bleibt als Basis/Austauschformat in der Liste wählbar**, ebenso
   `ml-parquet` für ML-Datensätze.
3. **Herunterladen (optional, zuletzt).** Erst für ein bereits
   gespeichertes Artefakt (`artifact_download`, Größen- + SHA-256-
   Prüfung wie bisher). Die Beschriftung „Datei herunterladen“ ist
   ersetzt; Herunterladen bleibt als Option erhalten.

Begleitende Fixes (Dashboard „nur Platzhalter, keine Daten“):

- Ursache war ein nicht laufender Server (Tab ohne Reload nach
  Serverstart trägt zudem ein altes CSRF-Token): Launcher-Start +
  Reload heilt die Sitzung.
- `SpotInstruments` wiederholt nur Transportfehler ohne HTTP-Status
  (beobachteter TLS-EOF von api.bybit.com, 2/5 Proben); HTTP-Fehler
  bleiben sofort sichtbar. Frontend retryt nur server-seitig als
  `retryable` deklarierte Fehler (max. 2×) statt pauschal nie.
- Die Bestandsleiste zeigt bei `coverage_get`-Fehlern eine sichtbare
  Fehlermeldung statt des neutralen Platzhalter-Balkens.

## 12. Ideen / weitere Schritte (bewusst zurückgestellt, nicht verloren)

- Eigene Registerkarte für Export/Download-Verwaltung, falls die
  Ablage wächst (Download bleibt bis dahin die optionale Stufe 3
  in der Infokarte).
- `coverage_get` für breite PT1M-Fenster begrenzen/bündeln
  (`pointBudget` bzw. Lücken seitenweise), damit Antworten nicht am
  1-MiB-Limit enden (2-Monats-Fenster heute `LIMIT`).
- Instrumentlisten aus dem Katalog/Cache statt nur Live-Abruf
  (gehört zum Provider-Adapter-Plan).
- Phase 4 unverändert: Tick-Pipeline, Instrument-Kategorien, Chart.
