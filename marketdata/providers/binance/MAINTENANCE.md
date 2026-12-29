# Binance-Adapter — Pflege (B2)

Zweiter Provider hinter denselben Ports wie Bybit (`app.JobFetcher`,
`app.ProviderPort`); kein UI-/Service-Sonderfall (06 B2). Deaktivierung
isoliert: nur diesen Adapter aus der Verdrahtung nehmen, Bybit bleibt.

## Oberfläche

- `FetchPage`/`FetchKlines`: `GET /api/v3/klines`, Intervall `1m`,
  halboffenes Fenster wird auf inklusive ms-Grenzen übersetzt
  (`end-1ms`), Turnover = Quote-Volumen (Feld 7).
- `FetchAggTrades`: `GET /api/v3/aggTrades`; Taker-Side aus
  `buyerMaker` (`m=true` ⇒ Taker `Sell`).
- `FetchDepth`: `GET /api/v3/depth`; Zeit aus `Date`-Header (Payload
  trägt keine Zeit) — dokumentierter Fallback wie Bybit-Ticker.
- `SpotInstruments`: `GET /api/v3/exchangeInfo`; Listing-Epoche bleibt
  unbekannt (kein Feld im Payload), nie geraten.
- Fehlerklassifikation wie Bybit: `429`/`418` = `RATE_LIMITED`
  retryable, `5xx` = `PROVIDER_DOWN`, Context-Abbruch = `TIMEOUT`.

## Prüfung

- Offline: `go test ./providers/binance/ -count=1` (Fixtures,
  Wiederholungstest, Quellenvergleich gegen Bybit-Fixture inkl.
  Parquet-Bytegleichheit bei gleichen Werten).
- Live (getrennt, nur öffentliche GETs, kein Key):
  `BINANCE_LIVE=1 go test ./providers/binance/ -run TestB2LiveProbes -count=1 -v`.
  Status je Capability in `inventory.go` (`liveEvidence`).

## Grenzen

Nur Spot-Rest (`klines`, `aggTrades`, `depth`). Futures/Optionen/
Margin/Streams sind nicht implementiert und bleiben als Restlücke in
`docs/round-two/B2-implementation.md` geführt — keine Behauptung über
nicht bediente Wege.

## Binance.US (parametrisierte zweite Instanz, 30.12.2026)

- Kein zweites Paket und kein Copy-Paste: `Adapter{BaseURL: BinanceUSBaseURL,
  ProviderID: BinanceUSProviderID}` nutzt denselben Client, dieselben
  Fixtures und denselben Offline-Vertrag. Kein Cross-Import zwischen
  Provider-Paketen (01/06 B2).
- Eigene Registry-ID `binance.us`, eigene Capability-IDs
  (`binance.us.spot.bars.pt1m` usw.), eigene Instrument-IDs
  (`instr_binance_us_<symbol>`), eigener Base-URL `https://api.binance.us`.
  Das Dashboard übernimmt den Provider automatisch aus `capabilities_list`.
- **Kein B2-Live-PASS** (`liveStatus: NOT_RUN`): die B2-Live-Belege
  gehören ausschließlich `api.binance.com`. Endpunktumfang,
  Nutzungsbedingungen und regionale Verfügbarkeit von Binance.US
  wurden in dieser Sitzung nicht primär verifiziert (Web-Recherche
  blockiert); keine Paritätsbehauptung, keine Live-Anfrage.
- Regression: `app/provider_binance_us_e2e_test.go` (Isolation gegen
  `binance.com` und `bybit`, 0 Fremdaufrufe) und
  `cmd/marketdata/providers_test.go` (Registry-/Worker-Bindung).
