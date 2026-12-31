# Round one · Provider-Fähigkeitskarte, erste Primärquellenprüfung

Stand: 25. Dezember 2026. Dokumentationsprüfung, kein Live-Abruf und keine Implementierung. Eine dokumentierte Funktion bedeutet nicht, dass jedes gewünschte Instrument und jeder historische Zeitraum derzeit tatsächlich verfügbar ist. Das Dashboard soll diesen Unterschied sichtbar halten.

| Provider | Belegte Fähigkeiten und Zugang | Offene Live-Prüfung |
|---|---|---|
| Bybit | REST-Kerzen für Spot/linear/inverse ab 1 Minute, bis 1000 Ergebnisse pro Seite; Instrumentenverzeichnis mit Pagination. https://bybit-exchange.github.io/docs/v5/market/kline ; https://bybit-exchange.github.io/docs/v5/market/instrument | Historie je Instrument/Intervall, konkrete Marktverfügbarkeit, regionale Zugangsbeschränkung |
| Binance Spot | Öffentliche Market-Data-Endpunkte ohne API-Key; öffentliche historische Datenarchive ohne Konto. https://developers.binance.com/docs/binance-spot-api-docs/rest-api/market-data-endpoints ; https://github.com/binance/binance-public-data | Abdeckung, Dateityp und Granularität je Symbol; Nutzungsbedingungen getrennt |
| Binance.US (30.12.2026 ergänzt) | Eigene Entität und eigener Endpunkt `https://api.binance.us`; über denselben parametrisierten Adapter wie Binance Spot registriert (`binance.us`), ohne B2-Live-Beleg. | Endpunktumfang/Parität zu `api.binance.com`, regionale Verfügbarkeit und Nutzungsbedingungen **nicht primär verifiziert**; `liveStatus: NOT_RUN` |
| FRED | Serien-Discovery und historische Veröffentlichungsstände (Vintages); Registrierung und API-Key erforderlich. https://fred.stlouisfed.org/docs/api/fred/series_search.html ; https://fred.stlouisfed.org/docs/api/api_key.html | Frequenz und Zeitraum je Serie |
| Hydromancer | Dokumentiert 1-Sekunden-OHLCV für Hyperliquid, partitioniertes Parquet, Fills und Orderbuch-Snapshots. https://hydromancer.xyz/hyperliquid-historical-data | Schlüssel, Kosten und Zugriff je Datenweg; Abdeckung je Markt |
| Dukascopy | Aktuelle Dokumentation beschreibt historische Tickdateien über S3 Requester Pays; Abrufkosten möglich. https://www.dukascopy.com/swiss/english/marketwatch/historical/ | Andere Zugangswege, konkrete Märkte und Kosten prüfen |

Korrekturen zur geteilten Recherche: Binance Spot benötigt für öffentliche Marktdaten nicht pauschal einen API-Key. Dukascopy darf nicht pauschal als kostenfrei bezeichnet werden. Tilla, biquote, LSE Data, Tiingo, Twelve Data, yfinance und IEX Cloud bleiben ungeprüfte Kandidaten; ihre behaupteten Kontingente dürfen nicht als bestätigte Dashboard-Werte erscheinen.

Für jeden künftigen Provider dieselbe Karte pflegen: Quelle und Stand, Auth, Datenfamilien, Markt-/Symbol-Discovery, kleinste Auflösung, historischer Horizont, Paginierung, Rate Limits, Einheiten, Zeitsemantik, regionale Verfügbarkeit, Gebührenindikator und Qualität der Live-Bestätigung. Nicht belegte Felder bleiben ausdrücklich unbekannt.
