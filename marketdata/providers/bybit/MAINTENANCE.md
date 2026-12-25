# Bybit-Adapter · Pflege- und Diagnoseablauf (A3-Skill)

Wiederverwendbare Beschreibung nach `06-umsetzung.md` §A3. Sie startet
keine Netzabrufe, keine Reparaturen und keine Rechteänderungen; sie
liefert einen lokalen Befund mit Belegen. Generierte Root-Dateien
(`models/`, `client_*.go`) werden nie manuell korrigiert.

## Eingaben

Provider-ID (`bybit`), Fähigkeit (z. B. `bybit.spot.bars.pt1m`), Umgebung
(local fixture / testnet / live — live nur mit ausdrücklicher Freigabe),
redigierter Fehlerbeleg (Status, Provider-Code, roher Body-Auszug ohne
Schlüssel), Dokumentationsstand (Gitlink-Pin in `libs/bybit-docs`) und
erlaubte Zugänge.

## Ablauf

1. **Offline zuerst:** bekannte Fixture gegen den Adapter laufen lassen
   (`providers/bybit/*_test.go`, lokaler `httptest`-Server). Erwartet/
   Beobachtet samt minimalem Reproduktionsfall festhalten.
2. **Quellenabgleich:** Endpoint/Topic in der gepinnten Doku
   (`docs/v5/market/kline.mdx`), generierte Methode/Typ im Root-Client,
   Fixture-Hash und Probezeit in der Inventarzeile verknüpfen
   (`inventory.go`, `BuildInventory`). Dokumentierte Angebote ohne
   generierte Methode bleiben als `dokumentiert-offen` sichtbar.
3. **Klassifikation:** Provideränderung / Zugang / Limit / temporäre
   Störung / echte Lücke / Parser / Discovery / ungeklärt. Wirkung bis
   Katalog, Feldauswahl, Chart, Rezept und Export verfolgen; nur den
   betroffenen Pfad einschränken (nie globale Sperrung).
4. **Befund ausgeben:** Beleg-IDs, Unsicherheit, betroffene Versionen,
   Reparaturvorschlag, Migrationsbedarf, erneut ausführbare Abnahme.

## Beispiele (verankerte Fälle)

- **Neues Antwortfeld:** bleibt im Roh-Capture (`Capture.Body`) und wird
  über `fields_list` sichtbar; typisierte Dekodierung ignoriert es, der
  Rohbeleg verliert es nie. Neuer Feldkatalog-Stand statt stiller
  Schemaänderung.
- **Geänderter Pflichttyp** (z. B. `list`-Elemente werden Zahlen statt
  Strings): Mapping sperrt mit benanntem Row-Fehler, alte Snapshots
  bleiben lesbar, kein Runden und kein stiller Typwechsel.

## B1-Familien (2026-12-25)

- **Bedient (offline + live):** Spot/Linear/Inverse-PT1M-Bars,
  Recent-Trades (Spot/Linear), Ticker-Quotes (Spot/Linear),
  Orderbook-Snapshots (Spot/Linear), Mark/Index/Premium-Klines
  (Linear), Funding-History und Open Interest (Linear) sowie
  Spot-Buch-/Trade-Streams mit Sequenz-Reducer (`stream.go`,
  `tradefeed.go`). Status je Zeile in `inventory_served.go`
  (`liveEvidence`); Korrektheit: `families_test.go`,
  `stream_test.go`.
- **Live-Probe (erneut ausführbar):** `BYBIT_LIVE=1 go test
  ./providers/bybit/ -run TestB1LiveProbes -count=1 -v` (je Familie
  getrennt benannt) und `-run TestB1LiveStreamBreakReconnectReplay`
  (Bruch → Resync/Replay). Nur öffentliche Marktdaten, kein Key.
- **Bekannte Fallen:** generiertes Orderbook-Modell kann Wire-Arrays
  (`[["preis","größe"]]`) nicht dekodieren → Roh-Parse in
  `rest_quotes.go`; generiertes WS-Orderbook-Modell verwirft `u` →
  eigener Wire-Parse in `stream.go`; Go-JSON faltet `S`/`s` (Side vs.
  Symbol) → explizites Symbol-Feld im Trade-Wire-Struct, Fixture in
  Live-Key-Reihenfolge (`S` vor `s`) als Regressionsschutz.
- **Offen bleibt:** alle übrigen dokumentierten Zeilen
  (Optionen, Liquidationen, Versicherungs-/Risiko-/Ratio-Endpunkte,
  Spread, Margin, übrige Streams u. a.) als `dokumentiert-offen`;
  keine Gesamtfreigabe bei Restlücken (06 B1).

## Nach separat beauftragter Korrektur

Alten Fehlerfall **und** neue Probe wiederholen, aktualisierte
Inventarkarte mit Prüfstand (`offline-bedient` / `live NOT_RUN` getrennt)
vorlegen. Ungeprüfte Wege bleiben offen; eine Gesamtfreigabe entsteht
nie aus einer Fixture.
