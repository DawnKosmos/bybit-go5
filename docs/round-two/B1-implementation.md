# B1 · Bybit-Familien und Streamverträge

Stand: Branch `dev/data-monster`, `marketdata/providers/bybit/`.
Auftrag: 06 B1 — Bybit-Familien/Zugänge systematisch vervollständigen,
live je Familie separat (Bars, Trades, Quotes, Buch, Derivate),
Streambruch und Replay getestet. Offline- und Live-Nachweise strikt
getrennt; Fixtures zählen nie als Live-Beleg (02).

## Umgesetzte Familien (Adapter + Fixture + Live-Probe)

| Familie | Capabilitys | Offline-Fixture | Live-Probe (2026-12-25) |
|---|---|---|---|
| Bars PT1M | `bybit.spot.bars.pt1m`, `bybit.linear.bars.pt1m`, `bybit.inverse.bars.pt1m` | `TestFetchSpotKlinePage…`, `TestB1FundingAscendingAndOICursor` (linear) | PASS je Kategorie (15 Bars/Fenster, 0 Overhang) |
| Mark/Index/Premium-Klines | `bybit.linear.mark.bars.pt1m`, `.index.`, `.premium.` | `TestB1FundingAscendingAndOICursor` (Mark, Volumen `Missing`) | PASS je Preisart (15 Bars) |
| Trades (REST) | `bybit.spot.trades.recent`, `bybit.linear.trades.recent` | `TestB1RecentTradesDedupeSort`, `…ConflictLocks` | PASS (60 Trades je Kategorie) |
| Quotes/Ticker | `bybit.spot.quotes.ticker`, `bybit.linear.quotes.ticker` | `TestB1TickersSpotLinear` | PASS (Bid/Ask/Last plausibel; Zeit aus `Date`-Header) |
| Buch (REST-Snapshot) | `bybit.spot.book.snapshot`, `bybit.linear.book.snapshot` | `TestB1OrderbookRawArrays` | PASS (25×25 Level, `u`/`seq`/`cts` gesetzt) |
| Funding | `bybit.linear.funding.history` | `TestB1FundingAscendingAndOICursor` | PASS (21 Punkte/7 Tage aufsteigend) |
| Open Interest | `bybit.linear.open-interest` | ebd. (Cursor `cur2` durchgereicht) | PASS (24 Punkte/24 h, 1h-Intervall) |
| Buch-Stream (WS) | `bybit.spot.book.stream` | `TestB1BookSnapshotDeltaGapResyncReplay`, `…DeltaBeforeSnapshotRefused` | PASS s. unten |
| Trade-Stream (WS) | `bybit.spot.trades.stream` | `TestB1TradeFeedReplayDedupeConflict`, `…WireMessage` | PASS s. unten |

Neue Domain-Typen (`marketdata/domain/events.go`): `Trade`, `Quote`,
`OrderBook`/`BookLevel`, `FundingPoint`, `OpenInterestPoint` — exakte
Dezimalstrings, fehlend bleibt leer (nie numerisch null), Provider-
Zeitstempel statt lokaler Empfangszeit.

## Streamvertrag: Bruch und Replay

- **Buch-Reducer** (`stream.go`): strikte `u+1`-Sequenz; Duplikate
  (`u ≤` angewendet) sind idempotente No-Ops (Replay-Overlap);
  Sequenzlücke → `resync-required`, Buch gilt als ungültig (E7),
  Deltas werden verweigert, bis ein frischer Snapshot resynct.
  Null-Größe im Delta entfernt die Ebene.
- **Trade-Feed** (`tradefeed.go`): Dedupe per `execId`; identischer
  Inhalt = ein Ereignis, widersprüchlicher Inhalt = Fehler statt
  stiller Überschreibung; Replay nach Reconnect zählt nur Neue.
- **Live-Fahrt** (`TestB1LiveStreamBreakReconnectReplay`,
  `BYBIT_LIVE=1`): Phase 1 Snapshot + 283 Deltas + 62 Trades;
  harter Verbindungsabbruch; Phase 2 frischer Snapshot (Resync) +
  266 Deltas, Trades wachsen auf 205, 0 Feed-Fehler.

## Im Live-Betrieb gefundene und behobene Mapping-Fallen

1. **Orderbook-Wire:** Das generierte Root-Modell (`b[0]`/`b[1]`-Tags)
   kann die dokumentierten Arrays `[["preis","größe"],…]` nicht
   dekodieren → dokumentierte Alternative Roh-Parse mit Capture
   davor (`rest_quotes.go`, 01).
2. **WS-Orderbook-Modell verwirft `u`:** Sequenzlücken wären damit
   unsichtbar → eigener Wire-Parse mit `u`/`seq`/`cts` (`stream.go`).
3. **Go-JSON faltet `S`/`s`:** Das Symbol `s:"BTCUSDT"` überschrieb
   die Taker-Side `S`, sobald es in der Live-Reihenfolge später kam →
   explizites Symbol-Feld im Trade-Wire-Struct; Fixture in
   Live-Key-Reihenfolge als Regressionsschutz.

## Inventar und Restlücken (keine Gesamtfreigabe)

252 Inventarzeilen aus dem gepinnten Dokumentationsstand:
**16 bedient + live geprüft** (Spot-Bars aus A3 + 15 B1-Zeilen, je
Zeile Evidenz-ID mit Capture-SHA-Präfix in `inventory_served.go`),
**236 dokumentiert-offen** und für Live `NOT_RUN` — darunter Optionen,
Liquidations-/Kline-/Ticker-Streams jenseits der zwei bedienten,
Long/Short-Ratio, Delivery-Preise, Versicherung, Risiko-Limits,
Historical Volatility, Spread- und Margin-Endpunkte. Gemäß 06 B1
schließen Restlücken eine pauschale Vollständigkeits- oder
Produktfreigabe aus; die oben gelisteten Familien sind einzeln
abgenommen (offline PASS, live PASS am 2026-12-25).

Live-Proben sind als gated Tests erneut ausführbar:
`BYBIT_LIVE=1 go test ./providers/bybit/ -run 'TestB1Live' -count=1 -v`
(je Familie separat benannt und fehlbar). Nur öffentliche
Marktdaten-GETs und -Streams; keine Keys, kein Handel, kein Konto.
