# Round one · MCP als Agentenzugang

Stand: 25. Dezember 2026. Nur Planung; kein Codeauftrag. Diese Ergänzung gehört zum selben modularen Datenbeschaffungs-Backend und Dashboard.

## Grundsatz

Ein MCP-Server stellt einem Agenten die fachlichen Funktionen bereit, die das Dashboard einem Menschen anbietet. Dashboard und MCP verwenden dieselbe Backend-Schnittstelle, Capability-Discovery, Validierung, Katalogzustände, Jobs und Auditspur. Kein zweiter Implementierungspfad mit abweichenden Regeln. Der bestehende API-Client bleibt unabhängig verwendbar; MCP und Dashboard sind optionale Zugänge.

## Fähigkeitsgruppen

| Dashboard-Funktion | MCP-Funktion |
|---|---|
| Provider-/Instrument-/Datenartenkarten | Fähigkeiten, Felder, Granularitäten, Zugriff und Prüfstand strukturiert auflisten |
| Abdeckung und Verfügbarkeit | verfügbare und lokal vorhandene Zeitbereiche mit Unsicherheit abfragen |
| Abrufplanung | Plan mit Ressourcenbedarf, fehlenden Bereichen und Grenzen erzeugen |
| Datenbeschaffung | geplanten Job starten, Status abfragen, pausieren und fortsetzen |
| Datenvorschau und Qualität | begrenzte Stichprobe und Qualitätsbericht abrufen |
| Kuration | Rezept vorbereiten, Auswirkungen ansehen, versionierten Datenstand erzeugen |
| Dataset-Schnitt und Feldfilter | Exportrezept, Zeitfenster, Segmentierung und Feldwahl vorbereiten und ausführen |
| Katalog und Bestand | Datenstände, Herkunft, Abhängigkeiten und Speicherkosten abfragen |
| Verwaltung | Löschvorschau, Referenzen, gezielte Löschung und Status prüfen |
| Wartung | Providerabweichung melden, Diagnose und betroffene Fähigkeiten abrufen |

MCP-Werkzeuge sollen Auswahllisten und IDs aus der Discovery entgegennehmen, nicht unkontrollierte freie Symbol-, Provider- oder Intervallnamen. Eine Agentenanfrage kann gültige Optionen zuerst abfragen. Die JSON-Schemas spiegeln erlaubte Werte und fachliche Fehlermeldungen; dynamische Optionen kommen aus einer Discovery-Funktion, da Schemas allein nicht immer aktuell sind. Große Datenmengen gehen als referenzierte lokale Dataset-Artefakte/Seiten, nicht als unbeschränkte Toolantwort.

## Gemeinsame Sicherheits- und Betriebsregeln

Lesen, Planen und Vorschau sind von Abruf, Export, Kuration und Löschung getrennt. Dieselben Berechtigungen und Freigabegrenzen gelten für Dashboard und Agenten; insbesondere löscht eine Agentenaktion keine Rohdaten aufgrund einer bloßen Vorschau. Konfigurierbare Limits für Jobgröße, Parallelität und Speicher; Job-ID und Idempotenz verhindern unbeabsichtigte Doppelabrufe. Jede Aktion protokolliert Akteur, Eingabe, betroffene Datenstände und Ergebnis. Ein Agent sieht niemals Geheimnisse eines Providers im Toolergebnis. Der MCP-Server exponiert nur explizit freigegebene lokale Ressourcen und wird nicht ungefragt ins Internet veröffentlicht.

## Abnahme auf Planungsebene

Jede bedienbare Dashboard-Aktion hat ein entsprechendes MCP-Werkzeug oder einen begründeten Ausschluss. Beide Zugänge liefern für dieselbe Abfrage denselben Datenstand und dieselben Optionen. Ein über MCP erzeugter Job erscheint im Dashboard und umgekehrt. Kuratierung und Löschung zeigen vor Ausführung dieselben Auswirkungen. Der Input-Data-API-Pflegeskill kann den MCP für Discovery und Diagnose nutzen, erhält aber keine impliziten Schreib- oder Löschrechte.

Offen bleiben konkrete MCP-Transporte, Authentifizierung, Rechte je Akteur und ob private Konto-/Handels-APIs überhaupt in den Datenumfang gehören. Diese Entscheidung wird nicht aus der Existenz solcher Funktionen im Client abgeleitet.
