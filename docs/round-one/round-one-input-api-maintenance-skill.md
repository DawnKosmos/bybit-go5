# Round one · Input-Data-API-Pflegeskill

Stand: 25. Dezember 2026. Entwicklungsanforderung, keine Implementierung in diesem Schritt.

Der spätere Codingagent erstellt **im selben beauftragten Entwicklungsabschnitt** einen Input-Data-API-Pflegeskill und baut ihn so auf, dass er mit den Provider-Adaptern und dem Dashboard gemeinsam gepflegt werden kann. Er soll nicht erst als spätere Idee vorgemerkt bleiben.

## Aufgabe und Schnittstellen

- Provider-Fähigkeitskarten, offizielle Dokumentation, Changelogs, zugängliche MCP-Schnittstellen und beobachtete Adapterantworten auf dem Stand des jeweiligen Laufs zusammenführen.
- Änderungen an Endpoint, Schema, Parametern, Auth, Rate Limits, Instrument-Discovery und historischer Reichweite erkennen und betroffene Adapterfähigkeiten, Dashboard-Auswahl sowie Datenprodukte zuordnen.
- Fehler reproduzierbar eingrenzen: Anfrageparameter ohne Geheimnisse, Providerantwort, Zeitpunkt, Dokumentationsstand, erwartetes Verhalten, tatsächliches Verhalten und kleinster betroffener Datenbereich.
- Ursachen als Provider-Änderung, regionaler/Account-Zugang, Limit, temporärer Fehler, Datenlücke, Parser-/Mappingfehler oder Dashboard-Discoveryfehler klassifizieren; bei Unsicherheit ausdrücklich unbekannt.
- Reparaturvorschlag mit Dokumentationsbeleg, Auswirkungen auf bestehende Daten, Migrationsbedarf und überprüfbaren Akzeptanzkriterien erstellen; Änderungen an Adapter, Katalog und UI aufeinander abstimmen.
- Nach einer ausdrücklich beauftragten Reparatur den betroffenen Fähigkeitspfad erneut prüfen und die Fähigkeitskarte aktualisieren. Nicht beobachtete Fähigkeiten bleiben unbestätigt.

## Betriebsprinzip

Der Skill ist ein wiederverwendbarer Diagnose- und Pflegeablauf mit Eingaben (Provider, Fähigkeit, Fehlerbeleg, Umgebung) und Ausgaben (Befund, Quellen, betroffene Datenstände, Vorschlag, Prüfprotokoll). Er benötigt nur erforderliche Zugriffe, redigiert Tokens und personenbezogene Inhalte, startet keine teuren oder massenhaften Abrufe ohne vorher festgelegtes Budget und verändert weder Daten noch Code automatisch. Seine Prüfungen dürfen die bestehende CSV-Nutzung nicht stillschweigend brechen.

Die Beschreibung des Skills, seine Eingabe-/Ausgabeverträge, Beispielbefunde und die Einbindung in den Entwicklungsablauf sind zusammen mit dem ersten Provider-Adapter zu liefern. Die konkrete Skill-Plattform und Ausführungsumgebung legt der Codingauftrag fest. Der Skill ersetzt weder dokumentierte Providerverträge noch menschliche Entscheidung über Löschung und inkompatible Migration.
