# Round one · Dashboard-Sammlung

Stand: 25. Dezember 2026. Nur fachliche Planung; kein Codeauftrag. Die Backend-Ideen zur Beschaffung, Kuration und ML-Ausgabe aus den vorigen Round-one-Dokumenten sind als vorläufiger Plan abgeschlossen. Dieses Dokument beschreibt die darauf aufsetzende Bedienoberfläche.

## Iststand und Ziel

Im sichtbaren Repository gibt es REST-/WebSocket-Client, Generator, Modelle, Beispiele und Dokumentation; im Wurzelverzeichnis ist kein erkennbares Dashboard oder Frontend enthalten. Ein vollständiger Nachweis für jedes Unterverzeichnis ist das nicht. Die Oberfläche wird als optionales Modul geplant; der Go-Client bleibt ohne Frontend verwendbar. Für Go ist ein kleiner HTTP-Server mit Standardbibliothek und serverseitiger HTML-Ausgabe ein naheliegender Startpunkt; ein Framework wird erst bei konkretem Bedarf entschieden. Das Dashboard soll über eine schmale, dokumentierte Backend-Schnittstelle auch in eine andere Oberfläche eingebunden werden können; „1–2 Zeilen“ ist ein Integrationsziel, kein belegtes Versprechen. Keine Veränderung der bisherigen öffentlichen Client-API oder der bestehenden CSV-Verbraucher.

## Bedienfluss

1. **Quellenkarte:** Provider und deren verifizierte Fähigkeiten anzeigen: Zugang, Märkte, Instrumente, Datenarten, Auflösungen, historische Reichweite, Rate Limits, Aktualität und Prüfstand. Dokumentierte, aktuell bestätigte und unbekannte Werte klar unterscheiden.
2. **Auswahl:** Provider → Marktart → Instrument/Chart → Datenart → verfügbare Granularität → abrufbarer UTC-Zeitraum. Optionen kommen aus Live-Discovery und lokalem Katalog; kein freies Textfeld für Provider, Währung/Symbol, Intervall oder Zeitgrenzen. Kalender, Suchauswahl und vorbelegte Zeitfenster sind Auswahlkontrollen. Wenn Discovery ausfällt, den letzten Stand mit Zeitstempel zeigen, aber nicht als live verfügbar ausgeben.
3. **Planvorschau:** Vor Start Zeitspanne, erwartete Partitionen/Zeilen, Speicher, Requests, Limit, vorhandene Abdeckung, fehlende Bereiche und nicht verfügbare Intervalle anzeigen. Kein stiller Abruf außerhalb des gewählten Bereichs.
4. **Beschaffung:** Historischen Dump, ergänzenden Backfill und optional Live-Fortsetzung als getrennte Jobs; Pause, Wiederaufnahme, Fortschritt, Fehler und Provenienz sichtbar. Nur fehlende Bereiche abrufen; alte Datenstandsrevisionen nachvollziehbar.
5. **Dataset-Zuschnitt:** Abrufzeitraum und Export-Zeitraum getrennt. Wiederverwendbare Dataset-Einheiten nach frei wählbarem erlaubtem Zeitraum oder Zeitabschnitt (z. B. Minute, 45 Tage, Jahr), Kalendergrenzen und Überlappungsregel. Ein Dreijahresabruf kann mehrere unterschiedlich große, versionierte Exporte speisen, ohne erneuten Provider-Abruf. Dataset-Größe, Beispielzahl und Speicher vor Ausgabe anzeigen.
6. **Kuration:** Qualitätsbefunde und Vorschau; Filter, Ausschlüsse, Lückenregeln, Revisionen, Transformationsrezepte und Splits als nachvollziehbare Operationen mit Vorschau der betroffenen Daten. Rohbestand und abgeleitete Stände getrennt; jede Aktion protokolliert.
7. **Verwaltung:** Speicherkarte mit Quelle, Größe, Zeitspanne, Abhängigkeiten und Referenzen. Löschen über genormte Dashboard-Aktion: Wirkung auf abgeleitete Datasets vorab anzeigen, explizite Bestätigung, Schutz bei aktiven Referenzen, nachvollziehbarer Vorgang. Speicherfreigabe und Rückholbarkeit als eigene Entscheidungen; keine heimliche Dateisystem-Kuration.
8. **Export:** CSV, partitioniertes Parquet, optionale Datenbank und ML-kompatible Profile. Rezept, Quellenhashes, Zeitsemantik, Dataset-Version, Split und Qualitätsbericht zusammen ausgeben; Datenvorschau und Downloadstand anzeigen.

## Alle Karten im Dashboard

| Karte | Sichtbar und auswählbar |
|---|---|
| Provider | Status, Zugangsart, belegte Fähigkeiten, Limits, Dokumentationsstand |
| Märkte | Kategorie, Instrument, Symbolhistorie, Preis- und Mengeneinheit |
| Datenarten | Kerzen, Trades, Quotes, Orderbuch, Funding, Open Interest, Indizes; nur belegte Auswahl |
| Abdeckung | Auflösung × Zeitraum × Instrument × Provider; vorhanden, lückenhaft, abrufbar, unbekannt |
| Jobs | Plan, Fortschritt, Retry, Lücken, letzte Aktualisierung, Kosten-/Speicherschätzung |
| Bestand | Rohpartitionen, normalisierte Events, Features, Datasets, Größen und Abhängigkeiten |
| Qualität | Vollständigkeit, Duplikate, Latenz, Revisionen, Ausreißer und Quellenkonflikte |
| Kuration | Filter/Transformation, Vorher-Nachher-Vorschau, Änderungsprotokoll |
| Dataset | Quelle, Exportfenster, Segmentierung, Labels/Splits, Fingerprint, Version |
| Verwaltung | Referenzen, Aufbewahrung, Löschvorschau, freigegebener Speicher |
| Wartung | API-Dokumentationsänderungen, betroffene Adapter, Diagnose und Reviewstatus |

## Speichergrundsatz

Der lokale Katalog soll alle tatsächlich beschafften Datenstände auffindbar halten, sodass derselbe identische Abschnitt nicht erneut heruntergeladen wird. „Alle jemals gezogenen Daten“ ist als gewünschte Standardeinstellung dokumentiert; Speichergrenzen, Korrekturen des Providers, verlorene Partitionen und bewusste Löschung sind ausdrücklich sichtbar. Parquet als primärer analytischer Datenbestand mit kleinem Metadatenkatalog ist ein Vorschlag; PostgreSQL oder andere SQL-Sinks sind optional. Eine DB und Parquet dürfen nicht unbemerkt widersprüchliche Wahrheiten führen. Vor Entscheidung Datenmenge, parallele Schreiber, Backup, Abfragen und Wartungsaufwand vergleichen.

## UI- und Integrationsregeln

Die Oberfläche stellt nur Fähigkeiten dar, die ein Adapter oder Bestand mit Beleg meldet. Ungültige Kombinationen sind nicht auswählbar und erklären den Grund. Zeitbereiche sind auf Verfügbarkeit und lückenfreie Unterbereiche begrenzt; Lücken können gezielt als Auswahl zugelassen werden, wenn sichtbar markiert. Offene API statt Kopplung an HTML: dieselben Operationen für eingebettete Oberfläche, eigenständiges Dashboard und Automatisierung. Konfiguration, Daten und Jobausführung bleiben lokal nutzbar. Keine automatische Löschung, kein Download und kein Export allein durch bloßes Öffnen der Oberfläche.

## Noch festzulegen

- Einzelplatz lokal oder Mehrnutzerbetrieb und dessen Zugriffsrechte?
- Soll der Rohbestand standardmäßig dauerhaft bleiben oder mit einstellbaren Speicherbudgets verwaltet werden?
- Welche Dataset-Segmentierung meint „1m“ konkret: eine Minute Zeitspanne oder ein anderes Maß? Kalenderzeit versus feste Anzahl Beispiele?
- Sollen Dataset-Exporte automatisch an Handelskalendern und Publikationsverzögerungen ausgerichtet werden?
- Welche Dashboard-Karten zuerst verbindlich sind und welche später folgen?

Weitere Provider-Angaben werden ausschließlich nach Prüfung offizieller Dokumentation in eine gesonderte Fähigkeitsmatrix eingetragen.
