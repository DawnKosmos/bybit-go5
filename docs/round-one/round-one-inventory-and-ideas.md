# Round one · Bestandsaufnahme und Erweiterungsideen

Stand: 25. Dezember 2026. Nur Analyse und Planung; keine Änderung an Programmcode. Die vier bereits vorgeschlagenen Punkte sind hier ausdrücklich aufgenommen: historisches Instrumentenregister für Symbolwechsel und Delistings, Qualitätsberichte über Lücken und Anbieterwechsel, Abruf-/Speicherschätzung sowie identifizierbare Datenstände für Training und Replay.

## Was bereits vorhanden oder vorgesehen ist

Die Bibliothek hat REST- und WebSocket-Client, umfangreiche generierte Markt- und Account-Methoden und einen Generator für Go-Modelle aus der Bybit-Dokumentation. README.md nennt bekannte Typfehler aus generierter Dokumentation und bittet um Issues. README.v2.md skizziert eine reproduzierbare Pipeline aus Dokumentationsparser, Zwischenmodell, Overrides, Generierung und Beispieldaten-Prüfung. Das Makefile enthält Submodul-Update, Generierung, vet und Build. Einiges ist Plan, nicht als vollständig umgesetzt nachgewiesen. Die neue Datenaggregation ist **zusätzlicher** Anwendungsbereich und sollte nicht den vorhandenen API-Client als vermeintlich bloßen CSV-Downloader missverstehen: CSV liegt in einer Anwendung, nicht im Kern dieser Bibliothek.

| Bestehender Ansatz | Beobachtbare Lücke oder offene Frage | Hilfe auf Planungsebene |
|---|---|---|
| Generierung aus Markdown der API-Dokumentation | README räumt Typfehler ein; Dokumentationsänderungen sind nicht automatisch korrekte Verträge | Abdeckungsregister je Endpoint/Feld; dokumentierte Overrides mit Begründung, Herkunft und Gültigkeit; reale anonymisierte Payload-Beispiele |
| REST und WebSocket | Unterschiedliche Frische, Sequenz und Wiederanlauf sind nicht als einheitliches Datenprodukt beschrieben | Gemeinsames Daten- und Qualitätsmodell; Live-/Historien-Abgleich, Sequenzlücken und Nachbefüllung |
| Viele generierte Endpoint-Methoden | Funktionsumfang ist schwer auffindbar; generiert heißt nicht geprüft | Maschinenlesbarer Fähigkeitskatalog: Produkt, Auth, Historie, Limits, Pagination, Status und Beleg |
| README.v2.md und Makefile | Plan behauptet weitere Ziele (z. B. Tests), tatsächliches Makefile prüft derzeit vet und Build | Planstand gegen Iststand markieren; Checkliste und Änderungsprotokoll der Generatorausgabe |
| README-Beispiele | Bei wechselnder API können Beispiele altern | Versionierte, überprüfte Nutzungsbeispiele und klare Fehlerdiagnose |
| Marktendpunkte | Kein durchgehender Weg von Rohantwort über Qualitätskontrolle bis reproduzierbarem Dataset sichtbar | Separater Datenbaukasten mit Provenienz, Katalog, Parquet/DB/CSV und Exportrezepten |

Diese Tabelle ist kein Testbericht und keine Behauptung, dass einzelne Methoden defekt sind. Vor konkreten Korrekturaufträgen muss der jeweilige Fall nachgewiesen werden.

## Zusätzliche Bausteine für Datenbeschaffung und Aufbereitung

- **Quellenentdeckung:** katalogisierte Märkte, Instrumente, verfügbare Zeiträume und Auflösung; getrennte Angaben für dokumentiert, per Probe bestätigt und unbekannt.
- **Abrufplanung:** gewünschte Abdeckung in Seiten, Laufzeit, Rate-Limit-Budget, Datenvolumen und Speicher zerlegen; kleine Vorschau; transparente Resume-Position.
- **Backfill plus Live-Fortsetzung:** historischen Import und Stream mit sichtbarer Überlappung zusammenführen; Duplikate entfernen und Lücken gezielt nachladen.
- **Zeit- und Einheitensemantik:** Handelszeit, UTC, Ereignis-, Empfangs- und Verfügbarkeitszeit; Spot/Derivat, Quote-/Basisvolumen, Preisart und Kontraktmultiplikator.
- **Qualität und Nachvollziehbarkeit:** Erwartungsraster nach Handelskalender, fehlende/verspätete Werte, negative oder widersprüchliche Preise, Sequenzsprünge und Anbieterabweichungen; Qualitätslabel statt stiller Datenkorrektur.
- **Transformationen als Rezepte:** Resampling, technische Merkmale, Normalisierung und as-of-Joins mit Parameter-, Quell- und Versionsprotokoll; keine zukünftigen Werte in frühere Zeitpunkte zurückreichen.
- **Dataset-Katalog:** Partition, Hash, Ursprung, Schema, Qualitätsbefund, Abrufzeit, Ableitung, Lizenz-/Zugangsmetadaten und Lösch-/Aktualisierungsstatus. Optional Rohdatenhaltung, ohne Pflicht zur doppelten Speicherung.
- **Exploration:** Abdeckungskalender, Preis- und Volumenverteilung, Liquidität, Regimewechsel und Vergleich der Quellen; abfragbare Metadaten statt bloßer Grafik.
- **Replay und Simulation:** marktgetreues Ereignisreplay mit Sichtbarkeitszeit, Spread, Gebühren und Datenlücken; deterministische Wiederholung.
- **Exportprofile:** CSV für Anschlussfähigkeit, Parquet für analytische Mengen, wählbare DB und Arrow/HF-kompatible Datenstände; keine Annahme, dass ein ML-Format alle Nutzer braucht.

## Weitere Hilfe für die bestehende Suite

Priorität 1: Generator- und Endpoint-Inventar, das Dokumentationsstand, generierte Methode, Beispielpayload, beobachtete Abweichung und manuelle Korrektur verbindet. Priorität 2: ein Diagnosepfad vom Fehlerbericht zur betroffenen API-Seite, zum Parser-/Override-Schritt und zur reproduzierbaren Regression. Priorität 3: klar ausgewiesene Wartungsreife der WebSocket-Teile einschließlich Reconnect, Subscription, Sequenz und Gap-Recovery. Priorität 4: nachvollziehbare Kompatibilitäts- und Migrationsübersicht für bestehende Client-Nutzer. Diese Vorhaben stehen neben dem Marktdaten-Baukasten, nicht als verdeckte Codeaufträge.

## Fragen für die nächste Planungsrunde

- Soll die Suite primär ein Bybit-API-Client bleiben, der optional Datenprodukte anbietet, oder ein unabhängiger Multi-Provider-Baukasten mit Bybit als Adapter werden?
- Was ist für deinen Kollegen wertvoller: verlässlichere bestehende API-Abdeckung, historische Marktdaten oder Live-Aufzeichnung?
- Welche Datenfamilie soll zuerst vollständig beschrieben werden: Kerzen, Trades oder Orderbuch?
- Welcher Grad an Rohdatenarchiv und lokaler Speicherung ist gewünscht?

Bis diese Fragen geklärt sind, sind die Prioritäten Vorschläge. Keine Implementierung wurde durchgeführt.
