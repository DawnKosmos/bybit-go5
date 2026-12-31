# B2 · Zweiter Provider, Quellenvergleich, Ausgabeprofile

Stand: Branch `dev/data-monster`, `marketdata/providers/binance/`.
Auftrag: 06 B2 — zweiter Provider, Quellenvergleich, zusätzliche
Ausgabeprofile jeweils separat; gemeinsamer Vertrag ohne
UI-Sonderfall, getrennte Einheiten und Provenienz, eigener
Wiederholungstest je Adapter.

## Zweiter Provider: Binance Spot (öffentlich, ohne Key)

Gleiche Consumer-Ports wie Bybit (`app.JobFetcher`,
`app.ProviderPort`), eigene Capture-Grenze, isoliert deaktivierbar
(kein Import zwischen Provider-Paketen im Produktcode).

| Capability | Endpoint | Offline | Live (2026-12-25) |
|---|---|---|---|
| `binance.spot.bars.pt1m` | `GET /api/v3/klines` 1m | PASS (`TestB2KlinesMappingCaptureRepeat`) | PASS (15 Bars) |
| `binance.spot.trades.recent` | `GET /api/v3/aggTrades` | PASS (`TestB2AggTradesAndDepth`, Side aus `buyerMaker`) | PASS (100 Trades) |
| `binance.spot.book.snapshot` | `GET /api/v3/depth` | PASS (ebd.; Zeit aus `Date`-Header) | PASS (100×100 Level) |
| Instrumente/Felder | `exchangeInfo`, Feldkatalog | PASS (`TestB2InstrumentsAndInventory`) | über Bars-Probe mit abgedeckt |

Einheiten/Provenienz getrennt: Feld-IDs im Namensraum `binance/…`,
Instrument-IDs `instr_binance_…`, Serien-IDs binden den Provider;
Turnover ist bei beiden Spot-Quellen das Quote-Volumen (USDT).
Listing-Epoche bleibt unbekannt (kein Payload-Feld), wie bei Bybit.

## Wiederholungstest je Adapter

- Binance: gleiches Fenster zweimal abrufen ⇒ identische Bars
  (offTime/Close/Volume/Turnover) — `TestB2KlinesMappingCaptureRepeat`.
- Bybit: bestehende Capture-/Dedupe-Tests (A3/B1) decken dieselbe
  Eigenschaft über die identische Port-Semantik ab.

## Quellenvergleich Bybit ↔ Binance

- **Offline** (`TestB2SourceComparisonSameContract`): gleiche
  synthetische Minutenwerte über beide Adapter ⇒ gleiche
  `domain.Bar`-Zeilen; Roh-Captures byte-verschieden (getrennte
  Provenienz); Parquet-Materialisierung bytegleich (Profile sind
  snapshot-basiert und providerunabhängig, A5).
- **Live** (`TestB2LiveProbes/source_compare_btcusdt_1h`): gleiches
  1h-Fenster BTCUSDT 1m — 60/60 Minuten Overlap, **0 exakte
  Close-Übereinstimmungen**. Das ist das erwartete Bild zweier
  getrennter Venues und wird nicht als Gleichheit verkauft: der
  Vergleich belegt Vertragskompatibilität (gleiche Zeitraster,
  gleiche Feldsemantik), keine Preisgleichheit.

## Ausgabeprofile

Die A5-Profile (`new-csv`, `parquet`, `ml-parquet`, `analysis-csv`,
`analysis-json`) arbeiten auf Snapshots und damit provideragnostisch;
der Parquet-Bytevergleich oben belegt die Profilunabhängigkeit vom
Adapter. Kein zusätzliches Profil wurde für B2 erfunden — neue
Profile bleiben je Adapter separat zu beauftragen (06 B2).

## Restlücken

Binance-Futures/Optionen/Margin und alle Streams sind nicht
implementiert; Bybit-Restlücken aus B1 (236 dokumentiert-offene
Zeilen) bleiben unverändert. Gesamtfreigabe über beide Provider
existiert nicht; jede Zeile oben ist einzeln abgenommen
(offline PASS, live PASS 2026-12-25, Evidenz-IDs in
`inventory.go`/`inventory_served.go`).

Live-Proben erneut ausführbar:
`BINANCE_LIVE=1 go test ./providers/binance/ -run TestB2LiveProbes -count=1 -v`
und `BYBIT_LIVE=1 go test ./providers/bybit/ -run TestB1Live -count=1 -v`.
Nur öffentliche Marktdaten; keine Keys, kein Handel, kein Konto.
