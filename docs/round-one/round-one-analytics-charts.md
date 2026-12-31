# Round one · Datenanalyse, Metriken und Charts

Stand: 25. Dezember 2026. Präzisiert die MCP-Planung. Nur Dokumentation, kein Code.

## MCP-Datengrenze

Datasets werden **niemals als vollständige Toolantwort** ausgegeben; auch ein Export erzeugt lediglich eine Referenz auf einen verwalteten lokalen Datenstand mit Metadaten. Für gezielte Arbeit darf ein Agent einzelne Zeilen, begrenzte Stichproben oder Spaltenausschnitte abrufen: explizite Spalten, Zeitraum/Offset und harte Obergrenzen. Im Normalbetrieb sind aggregierte Abfragen, Qualitätsberichte und Metriken der Standard. Rohzeilen werden nur bei gezielter Analyse angefordert. Das gilt auch für Dashboard-APIs: serverseitig begrenzen und paginieren.

## Analyse- und Auswertungsdienst

Ein gemeinsam von Dashboard und MCP genutzter, lesender Abfragedienst bietet Profile, Aggregationen, Zeitfenster, Gruppierungen, Vergleiche, Korrelationen und kontrollierte Stichproben. Berechnungen laufen nahe an Parquet/Katalog und geben kompakte Ergebnisse zurück. DuckDB mit offiziellem Go-Client ist der erste zu prüfende Kandidat: SQL über Parquet, spaltenbezogene und gefilterte Scans, Arrow-Schnittstelle. Apache Arrow Go/Parquet kann die Datenschnittstellen ergänzen. Das ist eine Werkzeugevaluation, keine Leistungszusage und kein selbstgebautes Pandas. Agenten erhalten vordefinierte, parametrisierte Analyseoperationen; freies SQL, falls später erwünscht, braucht gesonderte Rechte, Ressourcengrenzen und ausschließlich lesende Datenzugriffe.

Metriken: Abdeckung und Lücken je Instrument/Quelle/Intervall, Zeitverzögerung, Duplikate, Revisionen, Preis-/Volumenverteilungen, Spread, Liquidität, Volatilität, Ausreißer, Quellenabweichungen, Feature-Fehlwerte und Dataset-/Speicherkosten. Definition und Einheiten jeder Metrik versionieren. Finanzkennzahlen dürfen keine Qualität oder Vorhersagekraft vortäuschen.

## Dashboard-Seiten

- **Analyse und Metadaten:** Katalog, Schema, Provenienz, Qualitätskarten, Metriken, Filter-/Gruppierungsauswahl, Vergleich von Quellen und Datenständen, kuratierte Vorschau und Export der kleinen Analyseergebnisse.
- **Chart:** auswählbares Instrument, Markt, Quelle, Datenstand, Zeitraum und Granularität; Kerzen/Trades/Volumen, Lücken und Revisionen sichtbar. Nur den sichtbaren Ausschnitt und passende Aggregation an den Browser liefern, kein vollständiges Dataset.
- **Indikatoren:** registrierbare, versionierte Berechnung mit deklarierter Eingabe, Parametern, Warm-up, Zeit-/Einheitensemantik und Ausgabeserien. Overlays und eigene Paneele auf demselben Zeitraster; keine zukünftigen Werte im historischen Chart. Indikator-Ergebnis kann als getrenntes abgeleitetes Datenprodukt katalogisiert werden. Dieselbe Berechnung ist über MCP und Dashboard zugänglich.

Für den Finanzchart ist TradingViews **Lightweight Charts** als Browser-Bibliothek zu prüfen: Candlesticks, Streaming-Updates und Plugins für Indikatoren. Der Go-Server liefert begrenzte Serien; die Chartbibliothek läuft im Browser, nicht in Go. TradingView-Attribution und Lizenzhinweise beachten. Für allgemeine Metrikdiagramme ist Apache ECharts/go-echarts ein Kandidat. Beste Bibliothek und Performance werden mit realistischen Datenmengen, gewünschter Interaktion und Einbettungsaufwand verglichen, bevor eine Wahl endgültig wird.

Quellen: https://duckdb.org/docs/stable/clients/go ; https://duckdb.org/docs/current/guides/file_formats/query_parquet ; https://arrow.apache.org/docs/ ; https://tradingview.github.io/lightweight-charts/docs ; https://tradingview.github.io/lightweight-charts/docs/plugins/intro ; https://github.com/go-echarts/go-echarts .

## Zusätzliche große Bausteine

- **Vergleichsarbeitsfläche:** mehrere Märkte, Provider, Intervalle und Datenstände zeitlich ausgerichtet vergleichen.
- **Datenvertrauenskarte:** Kennzeichnung von Original, Revision, Imputation, Aggregation und nicht beobachtetem Zeitraum bis in Chart und Export.
- **Analyse-Rezepte:** gespeicherte, reproduzierbare Metrik- und Indikatorkonfigurationen mit Version und Ergebnishash.
- **Anomalie-Triage:** auffällige Werte, Quellkonflikte oder Ausfälle aus der Metrikansicht direkt als Kurationsfall öffnen.
- **Ressourcenbudget:** jede Analyse mit geschätztem Scanvolumen, Laufzeitlimit und Abbruchmöglichkeit; lange Jobs asynchron.
- **Zeitsynchronisation:** Eventzeit, Publikationszeit und lokale Empfangszeit umschaltbar, um scheinbare Vorhersagesignale aufzudecken.
- **Beobachtbarkeit:** Abruf-, Katalog-, Transformations- und Analysejobs mit Ursache und Datenwirkung nachvollziehen.

Offen: Welche konkreten Finanzmetriken zuerst, welches Indikator-Interface, welche maximalen Zeilen-/Zeitgrenzen für Agenten und ob SQL für fortgeschrittene Nutzer angeboten wird. Diese Entscheidungen folgen einem späteren Entwicklungsauftrag.
