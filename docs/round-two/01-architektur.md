# 01 · Architektur und Entscheidungen

Planungsbasis ee3443f4983dbccc3c102d49708ba0e1474bbb94. Die elf Round-one-Dokumente bleiben als Anforderungsherkunft bestehen. Bei Konflikten gilt round-one-completeness vor älteren Vorschlägen. Diese Runde entscheidet die offenen technischen Fragen. Zahlen sind überprüfbare Startwerte für den lokalen Betrieb, keine gemessenen Leistungen oder Anbieterlimits.

## Produktgrenze

Ein optionales Go-Modul unter marketdata/ im selben Repository. Ein lokaler Dienst besitzt den Katalog und alle Schreibvorgänge. **Verbindliche Betriebsvorgabe (Sebastian, 30.12.2026): Localhost-only, kein externer Zugriff** — numerische Loopback-Adressen, kein Wildcard/LAN/Tunnel/Deploy; festgeschrieben in [`../localhost-only-vorgabe.md`](../localhost-only-vorgabe.md) und durch `validateLoopbackAddr` fail-closed erzwungen. Daneben bleibt die bestehende Bibliothek selbständig installierbar. Keine neuen Abhängigkeiten, Buildschritte oder API-Änderungen im Root-Modul. Keine Umbenennung des in go.mod deklarierten Moduls github.com/DawnKosmos/bybit-go5. Für die Entwicklung verschachteltes Modul mit diesem Präfix und Suffix /marketdata, lokale Bindung des Root-Moduls über temporären Go-Workspace. Beide Module separat mit deaktiviertem Workspace prüfen, sobald eine passende Root-Version auflösbar ist. Für Veröffentlichungen erst Importpfad, Version und tatsächlichen Distributionsort klären. Niemals still gegen eine abweichende Upstream-Version testen.

| Bereich unter marketdata/ | Verantwortung | Darf kennen |
|---|---|---|
| domain | IDs, Zeit, Einheiten, Bar, Regeln, Fehler | Go-Standardbibliothek |
| app | Anwendungsfälle, Autorisierung, Planung, Jobzustände, Portdefinitionen | domain |
| providers/bybit | Endpoint-Zuordnung, Transport, Pagination, Decoder | Ports, Root-Client |
| storage | Objekte, SQLite-Katalog, Parquet, Integritätsprüfung | Ports, Dateisystem |
| compute | Qualitätsregeln, Transformation, Metriken, Indikatoren | domain, lesende Ports |
| outputs | Formatprofile und atomare Publikation | lesende Ports und Artefaktspeicher |
| transport | HTTP, lokale MCP-Brücke | gemeinsame Operationsverträge |
| web | Oberfläche und Einbettung | generierter HTTP-Client |
| cmd | Verdrahtung, Lebenszyklus und Konfiguration | konkrete Adapter |

Go-Kontexte reichen Abbruch und Fristen durch. Ports beim Verbraucher definieren. Keine universelle Providerklasse mit leeren Methoden. Inventar, historischer Seitenabruf, Stream und Dekodierung sind getrennte Fähigkeiten. Der Dienst übernimmt Budget, Wiederholung, Speicherung und Fortschritt. Der Provider kennt die Bedeutung seiner Cursor und Fehler. Ein neuer Provider ergänzt Registrierung, Mapping und dieselbe Testsuite. Kein Provider-Switch in UI, Export oder Planner.

## Erster Datenweg

1. Gesamtes öffentliches Bybit-Marktdatenangebot inventarisieren. Zuerst Spot, historische abgeschlossene Handelskerzen mit PT1M. Symbol und Zeit per bestätigter Auswahl. Linear und inverse danach getrennt prüfen. Keine Vermischung von Handels-, Mark-, Index- und Premiumpreisen.
2. Bestehende Einstiegspunkte in client_market.go sind GetMarketInstrumentsInfoSpot und GetMarketKline. Das README-Beispiel mit GetKline ist keine Vertragsgrundlage. client.go akzeptiert einen eigenen HTTP-Client und dekodiert intern. Daher eigener begrenzender RoundTripper pro Abrufkontext, der Antwort und Transportmetadaten vor der typisierten Dekodierung sichert und den Body wieder lesbar bereitstellt. Keine globale Zuordnung über „letzte Antwort“. Öffentlicher Client ohne Account und Debug, nur freigegebene Ziele, keine fremden Redirects. HTTP-Status, Provider-Code und Dekodierung separat auswerten. Auch bei Modellfehler bleibt die Antwort prüfbar.
3. Rohantwort dauerhaft registrieren, dann normalisieren, prüfen, partitionieren und als Snapshot publizieren. Auf demselben Snapshot laufen Chart, Profil, Kuration und Export. Kein Providerkontakt aus einer Leseoperation.
4. Ein zweiter Adapter beginnt erst nach bestandener Wiederholung mit abgeschaltetem Netz. Binance Spot als nächster Kandidat für REST und Archiv, getrennte Fähigkeiten. FRED, Hydromancer, Dukascopy und übrige Kandidaten aus der Provider-Karte bleiben Recherche. Kein Zugriff mit Schlüssel, Konto, Gebühren oder unbekannter Kostenlage ohne eigene Freigabe. Private Konto- und Handelswege bleiben außerhalb des Dienstes.

## Speicherentscheidung

SQLite für transaktionale Metadaten und Jobsteuerung, WAL lokal, Fremdschlüssel aktiv, serialisierte kurze Schreibtransaktionen. Unveränderliche komprimierte Rohobjekte und Parquet für analytische Daten. Arrow als Batchgrenze bei Bedarf. DuckDB über den offiziellen Go-Client als isolierter lesender Analyseadapter. Keine zweite Katalogwahrheit. Vor Festlegung Compiler, native Abhängigkeiten, Offline-Paketierung, Lizenz und Zielplattform reproduzierbar prüfen. Bei untragbarer nativer Abhängigkeit dieselben Basisoperationen über Arrow-Go-Batches testen und Entscheidung dokumentieren. PostgreSQL ist späteres Exportziel. Keine Cloud, kein Broker, kein verteilter Scheduler im lokalen Profil.

## Betriebsgrenze

Ein lokaler Betreiber, mehrere getrennte Akteur-IDs. Alles opt-in, einschließlich Start der Zugänge, Netz, Discovery-Proben, Live, Schreibaktionen und Zeitpläne. Nur explizit aktivierte kostenlose öffentliche Wege. Keine externen Ressourcen beim UI-Start. Rohbestand dauerhaft bis zur bestätigten Löschung. Standardreserve max(5 GiB, 10 % des Volumes), konfigurierbares zusätzliches Bestandslimit. Reservierungen laufender Jobs einrechnen. Bei Unterschreitung vor der nächsten Seite pausieren, bei Schreibfehler keinen Fortschritt behaupten. Keine automatische Verdrängung. Mehrnutzerbetrieb und entfernte Freigabe brauchen ein eigenes Betriebsmodell.

## Erweiterung ohne Neuentwurf

Trades mit Quell-ID, Preis, Menge und Richtung, Quotes mit beiden Seiten und Größen, Buch mit Snapshot-ID, Sequenzbereich und geordneten Aktionen je Preisniveau, Funding mit Bezugsperiode, Open Interest mit Einheit, Index und Verhältnis mit Definition. Instrumentenversionen führen Basis, Quote, Settlement, Multiplikator, Tick, Lot, Status, Alias und Gültigkeit. Externe Reihen ergänzen Kalender, Publikation und Vintage. Je Familie eigener Schlüssel, Qualitätsnenner, Mapping und Testbeleg vor Aktivierung. Replay sortiert nach belegter Sichtbarkeit, dann Quellsequenz und stabiler ID. Spread, Gebühren und Lücken nur aus ausgewiesenen Eingaben. Keine Handelsausführung.

## Verbindliche Präzisierungen aus dem Audit (F2, F3, F13)

Die Capture-Grenze liegt vor jeder typisierten Dekodierung; Vertrag und Recovery stehen in 02. A0 prüft anhand eines lokalen HTTP-Testservers, ob der Root-Client Status, Body und Fehler vollständig über seinen injizierbaren Client erfassen lässt. Falls nicht, verwendet ausschließlich marketdata einen separaten öffentlichen HTTP-Adapter mit derselben Endpoint-Zuordnung und denselben Fixtures; kein Eingriff in Root. Entscheidung samt Reproduktionsfall dokumentieren.

Inventar bedeutet nicht Adapterliste: A3 erstellt einen versionierten, quellengebundenen Angebotssnapshot nach 02, B1 bearbeitet dessen öffentliche Familien und Zugangswege. Neue oder geänderte Angebote erzeugen einen neuen Inventarstand, keine rückwirkende Änderung.

Dependency-Gate: A0 dokumentiert Ziel-OS/Architektur, Go-Version, Root-Baseline und Offline-Build. Vor A2 SQLite-Treiber, vor A3 Parquet-Writer, vor A6 DuckDB/Arrow und vor A8 Web-Stack anhand eines minimalen reproduzierbaren Builds auswählen. Je Dependency direkte und transitive Versionen, Lizenz/NOTICE, native Laufzeit, Plattformmatrix, Offline-Installierbarkeit, Sicherheitsbefunde und Größen-/Leistungsprobe in Entscheidungstabelle festhalten; Lockfiles bzw. go.sum verbindlich. Keine ungeprüfte Lizenz oder inkompatible Plattform freigeben. Rückweg: letzte funktionierende Version und kompatibles Speicherformat, bei Formatwechsel Migration mit Backup. Alternativen nur gegen identische Fixtures und Messziele bewerten. Keine Versionsnummer ohne tatsächliche Prüfung erfinden.
