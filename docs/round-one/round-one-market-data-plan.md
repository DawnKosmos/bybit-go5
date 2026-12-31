# Round one · modularer Marktdaten-Baukasten (Plan)

Stand: 25. Dezember 2026. Dieses Dokument hält Anforderungen und Vorschläge auf hoher Ebene fest; es autorisiert keine Implementierung. Öffentliches Dokument: keine Verweise auf interne Projekte oder Dateien.

## Ziel und Grenzen

Aus dem bestehenden Bybit-Go-Client soll ein unabhängig nutzbarer Baukasten für Marktdaten werden. Provider-Eingang, kanonische Daten, Verarbeitung, Katalog und Ausgaben sind austauschbare Bausteine. Die vorhandene CSV-Nutzung bleibt als Ausgabe erhalten. Die konkrete Paket- und Fabrikstruktur, API-Kompatibilität und Reihenfolge werden vor Umsetzung entschieden. Keine Anbieter-spezifischen Begriffe im Kernschema; Originalfelder und Rohdaten müssen nachvollziehbar bleiben.

Der vorhandene Client umfasst mehr als den neuen Marktdatenpfad. Seine übrigen APIs und bestehenden Nutzer dürfen durch die Planung nicht stillschweigend umdefiniert werden. Ein separates Modul oder Subpackage innerhalb des Go-Moduls ist als erste Struktur zu prüfen. Produktionscode bleibt in diesem Schritt unverändert.

## Architekturvorschlag

1. **Provider-Adapter:** capabilities entdecken (Instrumente, Granularität, Historie, Auth, Rate Limits, Zeiträume), Seiten laden oder Live-Stream konsumieren, Retries und Checkpoints. Erst Bybit; weitere Anbieter einzeln und nach dokumentierter Prüfung.
2. **Kanonischer Ereignisstrom:** typisierte Trades/Ticks, Quotes, OHLCV-Bars, Orderbuch-Snapshots und -Deltas, Funding, Open Interest, Indizes sowie instrument- und kalenderbezogene Metadaten. Zeitpunkte unterscheiden Ereigniszeit, Publikations-/Empfangszeit und Verfügbarkeit. Quelle, Symbol, Marktart, Preis-/Mengeneinheit, Zeitzone, Revision, Sequenz und Provenienz mitführen. Rohantwort optional unverändert ablegen.
3. **Prüfung und Transformation:** Schema, Sortierung, Duplikate, Lücken, Ausreißer, Revisionen, Marktpausen und Währungs-/Kontrakteinheiten prüfen; Resampling ausschließlich aus geeigneten feineren Daten. Fehler und Vollständigkeit explizit berichten, nicht interpolieren ohne Entscheidung. Batch und Streaming auf denselben Verträgen.
4. **Katalog und Speicher:** lokale partitionierte Parquet-Dateien als vorgeschlagener analytischer Standard, Manifest/Katalog mit Schema-Version, Quelle, Zeitraum, Instrument, Hash, Qualitätsstatus und Ableitungskette. DB-Sink als Plugin: zunächst DuckDB oder SQLite für lokale Abfragen/Metadaten evaluieren, später nutzergewählte SQL-/Zeitreihendatenbank. Nicht DB und Parquet zu konkurrierenden Wahrheiten machen; konsistente Wiederaufnahme und atomare Publikation.
5. **Ausgabe-Adapter:** CSV weiterhin verfügbar; Parquet-Dataset und DB; ML-fertige Tabellen, Sequenzfenster und optionale Hugging-Face-Datasets-kompatible Exporte. Format, Sharding, Splits und Metadaten sind austauschbar. Der Kern erstellt keine trainingsspezifischen Labels nach versteckten Regeln.

## Forschungsrelevante Daten

| Gruppe | Beispiele | Nutzen / besondere Vorsicht |
|---|---|---|
| Preis und Handel | 1-Minuten-Bars bei Bybit, Trades, Quotes, Bid/Ask, Volumen | Richtung, Liquidität, Spread; Kontrakt und Spot strikt trennen |
| Markttiefe | Orderbuch-Snapshots und Deltas | Imbalance und Slippage; Sequenzen und Verlust im Stream erkennen |
| Derivate | Funding, Open Interest, Mark-/Index-/Premiumpreis, Long/Short-Verhältnis | Hebel- und Basis-Signale; unterschiedliche Publikationszeit beachten |
| Instrumente | Listing, Tickgröße, Lotgröße, Status, Kontraktart | Einheitliche Symbole und zeitabhängige Spezifikationen |
| Externe Quellen | Makro, Aktien, FX, Rohstoffe, News nur nach Providerprüfung | Veröffentlichungszeit, Korrekturen und Handelskalender sind entscheidend |

Für ML: Zeitfenster und Zielhorizont als explizite Rezepte; chronologische Splits mit Sperrabstand bei überlappenden Labels; nur zum Entscheidungszeitpunkt bekannte Features; Normalisierung auf Training fitten; Baselines, fehlende Werte, Kosten, Signalhäufigkeit und Klassenbalance dokumentieren. Trainingsdatasets referenzieren unveränderliche Datenstände und Rezeptversionen. Der Baukasten liefert Daten und reproduzierbare Ableitungen, nicht Modellarchitektur, Training oder Erfolgsaussagen.

## Provider-Kandidaten · noch keine Integrationszusage

Bybit ist der erste Adapter (Spot/linear/inverse, öffentliche Kerzen ab 1 Minute; weitere öffentliche Marktendpunkte gesondert). Als Recherche-Backlog: Binance (Sekundenkerzen und Trades), Dukascopy (historische FX-Ticks), Hydromancer/Hyperliquid (Parquet/feine Kryptodaten), Tilla, biquote, LSE Data, Tiingo, Twelve Data, yfinance, IEX Cloud sowie FRED für Makro. Die geteilte DeepSeek-Recherche ist ein Ideengeber, **keine verifizierte Anbieter-Matrix**: insbesondere Tarife, API-Key-Pflicht, Historie, Granularität, Rechte und Bestand können abweichen. Vor einem Adapter Primärdokumentation, Beispieldaten, Zeitsemantik, Quoten und Kontinuität prüfen. Keine Platzhalter als funktionierende Provider ausweisen.

Quellen für den ersten Bybit-Adapter: https://bybit-exchange.github.io/docs/v5/market/kline ; https://bybit-exchange.github.io/docs/v5/market/instrument ; https://bybit-exchange.github.io/docs/api-explorer/v5/market/market ; https://bybit-exchange.github.io/docs/v5/ws/connect .

## API-Änderungen und Pflege

Ein optionaler Wartungs-Workflow beobachtet offizielle Changelogs, Schema-/Contract-Änderungen und Fehlerberichte. Er reproduziert einen Defekt mit redigierter Anfrage/Antwort, klassifiziert Ursache (Provider, Auth, Rate Limit, Schema, Datenlücke, eigener Adapter), verlinkt aktuelle Primärdokumentation, schlägt minimalen Patch und Regression vor und dokumentiert Entscheidung und Rollback. Keine automatische Reparatur oder Produktionsfreigabe. Ein möglicher Analyse-Skill beschreibt diesen Workflow, erhält nur nötige Leserechte und fragt bei Änderungen nach Freigabe. „Luna“ kann mit einer gesonderten Beauftragung die jeweiligen offiziellen API-Dokumente und Abweichungen sammeln; hier wurde kein Agent beauftragt.

## Weitere nützliche Bausteine

- Instrumentenregister mit Alias, Delisting und historischer Spezifikation.
- Qualitätsbericht je Partition inklusive Lücken, Duplikaten, Verzögerung und Anbieterwechsel.
- Deterministisches Replay derselben Events für Forschung und Live-Pipeline.
- Ressourcenschätzung vor Abruf (Zeilen, Speicher, Requests, verfügbare Historie).
- Provider-Vergleich für dasselbe Instrument und Zeitfenster; Konflikte sichtbar statt still gemittelt.
- Schema- und Rezeptversionierung, Exportmanifest und nachvollziehbare Wiederherstellung.
- Lokale Abfrage-/Vorschaufunktionen ohne verpflichtenden Cloud-Dienst.

## Offene Entscheidungen vor Umsetzung

1. Eigenständiges Subpackage, separates Go-Modul oder neues Repository? Kompatibilität zum bestehenden Client und Veröffentlichungsweg festlegen.
2. Welche Provider und Datenfamilie zuerst: Bybit-1-Minuten-Kerzen, Trades oder Orderbuch?
3. Soll der Katalog Datei-Manifeste mit DuckDB-Abfragen oder eine SQLite-Metadatenbank nutzen? Welche DB-Adapter werden tatsächlich benötigt?
4. Welches kanonische Format für Dezimalzahlen, Orderbuch-Deltas und Ereigniszeit? Wie lange Rohantworten aufbewahren?
5. Wie weit reicht ein ML-Export: generische Arrow/Parquet-Splits oder zusätzlich ein dedizierter Hugging-Face-Datasets-Adapter?
6. Welche Qualitätsgrenzen blockieren Publikation, und welche erlauben markierte Lücken?
7. Wie werden Wartungsworkflow, Review und Verantwortung organisiert?

Erst Verträge und eine vertikale Scheibe Bybit → kanonische Bars → Qualitätsmanifest → Parquet/CSV → reproduzierbarer ML-Export entwerfen; weitere Adapter folgen nach nachgewiesener Austauschbarkeit.
