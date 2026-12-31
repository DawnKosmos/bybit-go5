# Audit zu Round two · Umsetzbarkeit und Vollständigkeit

Stand: 25. Dezember 2026. Geprüft: `plan/round-two` bei `d2c8799180e63687c80a1aefa3654eabadd89b64` gegen die elf Dokumente aus `plan/round-one` bei `ee3443f4983dbccc3c102d49708ba0e1474bbb94`. Nur Planungsbefund; kein Code, kein PR, keine Freigabe zur Umsetzung. Die folgenden Punkte sind offene Verträge, keine nachgewiesenen Programmfehler.

## Urteil

Die Richtung ist schlüssig: optionales Modul, gemeinsamer Dienst für HTTP/MCP/UI, Rohbelege, Snapshot und Revision, lokale Budgets, Feldprojektion, Qualitätsberichte, kuratierte Exporte und spätere Provider-Erweiterung sind enthalten. Ein Codingmodell kann **A0** beginnen. Für einen unbegleiteten Gesamtauftrag **A1–A8/B1/B2** ist der Plan noch nicht deterministisch genug. Die nachfolgenden Befunde vor dem jeweils angegebenen Paket entscheiden und als Tests/Verträge in den Plan übernehmen. „Bedient“ oder „abgenommen“ gilt nicht allein aufgrund einer Fixture.

## P0 · Vor einem Gesamtauftrag schließen

### F1 · Paketfolge und Querschnittsvertrag widersprechen sich

`03-operationen.md` verlangt je Operation versionierte Schemas und gemeinsame HTTP/MCP-Verträge, `06-umsetzung.md` liefert HTTP/MCP aber erst in A7, die vollständige Transportgleichheit ist Voraussetzung für A8 und E1. A1 nennt bereits das Operationsregister, doch A2–A6 könnten beliebige interne Typen bauen und erst A7 die Schnittstelle herausfinden. **Festlegen:** A1 liefert das maschinenlesbare Register mit Schemas, Fehlern, Berechtigungen und minimalem lokalen Transport-/Contract-Test; A2–A6 füllen die Verträge inkrementell. A7 härtet und vervollständigt die Transporte. Pro Paket explizite Operationen und Testfälle zuweisen; E1 erst nach A8. Falls stattdessen A7 erstmals Verträge definiert, A1 und die Abnahmen entsprechend ändern.

### F2 · Rohbeleg ist vor erfolgreicher Dekodierung nicht vollständig definiert

`01-architektur.md` schlägt einen `RoundTripper` um den bestehenden Root-Client vor. `02-daten.md` verlangt **jede tatsächlich empfangene Antwort** samt unbekannten Feldern, Fehlern und Metadaten dauerhaft. Offen bleiben Streaming/Body-Limit, Dekompression, HTTP-Fehler, Header-Redaktion, Redirects, Abbruchfragment und der Zeitpunkt, ab dem ein Providerrequest als verbraucht gilt. Nach Crash zwischen empfangenem Body und Katalogtransaktion darf ein Retry nicht stillschweigend den ersten Beleg verlieren. **Festlegen:** maximale Bodygröße und Verhalten bei Überschreitung; sichere Header-Allowlist und Hash über exakt benannte Bytes; Reihenfolge von gesichertem Rohobjekt, Request-Identität und Checkpoint; Wiederanlauf für alle Crashpunkte. Prüffälle für 200, 429, ungültiges JSON, neues Feld, abgebrochenen Body und große Antwort. Ist die Root-Client-Kapsel technisch nicht belastbar, einen separaten Provider-HTTP-Adapter als ausdrücklich begründete Alternative vorsehen, ohne Root-API zu ändern.

### F3 · „Vollständig“ braucht einen endlichen, prüfbaren Inventar-Scope

Round one verlangt das vollständige **angebotene** Provider-Spektrum sichtbar, auch nicht bediente Wege. A3 nennt „gesamtes Inventar“, B1 erst später die Familien und Zugänge. Ohne Definition des Inventar-Snapshots kann ein Codingmodell A3 als „Spot-Kerzen inventarisiert“ abschließen. **Festlegen:** A3 inventarisiert alle zu einem dokumentierten Stichtag recherchierten öffentlichen Marktdatenfamilien und Zugangswege Bybits einschließlich dokumentierter, offener, blockierter und unbekannter Kombinationen; Schema der Inventarzeile, Quellenstand, Discovery-Paginierung und Abgrenzung öffentlich/privat. Für jede Zeile getrennt `inventarisiert`, `bedient` und `live geprüft`. A3 schließt nur den ersten Barpfad ab; B1 schließt Angebotstiefe nach expliziter Vollständigkeitsprüfung, ohne universelle Historienverfügbarkeit zu behaupten. Ohne genehmigte Provider-Netzprüfung bleibt Live-Status offen und A3/B1 fachlich partiell.

### F4 · Sicherheitsmodell für lokale Akteure ist nicht ausführbar beschrieben

`03-operationen.md` verlangt eine lokale Einmalsitzung über Betreiberübergabe und MCP-Akteurnachweis über Unix-Socket, untersagt aber Selbstbestätigung einer Löschung. Wer stellt Identitäten aus, wie wird der Betreiber unabhängig vom MCP-Agenten identifiziert, wie erfolgt Rechtevergabe/-entzug, und wie läuft der getrennte Freigabeschritt technisch? **Festlegen:** Startzustand ohne Rechte, lokaler Bootstrap und Eigentümernachweis, Session-Lebensdauer/Rotation, Socket-Dateimodus, Zuordnung OS-Benutzer ↔ Akteur, konkrete Bestätigung für `delete_confirm` nur über getrennten Betreiberkanal, CSRF-/Origin-Grenze und Recovery bei verlorenem Betreiberzugang. Vertragsfälle: Agent kann Löschbestätigung nicht selbst erteilen; entzogenes Recht stoppt vor nächster Seite; fremder Akteur sieht keine Artefakte. Keine automatische Aufweichung bei fehlender UI.

### F5 · Historische Sichtbarkeit und Revisionsauswahl sind für ML nicht hinreichend bestimmt

`02-daten.md` unterscheidet Publikation, Empfang und Vintage; `04-analyse.md` fordert Features ohne Zukunftswerte. Ein später heruntergeladener historischer Datensatz darf für einen früheren Entscheidungszeitpunkt nicht als damals bekannt gelten. Unklar sind die exakte Ordnungsregel bei gleichen Zeiten, unbekannter Publikation, nachträglich korrigierten Instrumentdaten und Revisionskonflikten sowie die Sichtbarkeitsregel für train/validation/test. **Festlegen:** versionierte `asOf`-Auswahl pro Zeile und Instrument/Kalender, streng und simuliert als getrennte Modi; bei unbekannter damaliger Verfügbarkeit im strengen Modus ausschließen; Zeitpunkt der Featureberechnung und des Labels sowie zulässiger Horizont; Test mit rückwirkender Korrektur und späterem Backfill. Auditbeleg muss für jedes ML-Beispiel verwendete Revisionen und Sichtbarkeitsgrenze zeigen.

## P1 · Vor den jeweiligen Paketen präzisieren

### F6 · Katalog- und Datei-Transaktion benötigt ein konkretes Zustandsprotokoll (A2)

`02-daten.md` beschreibt atomare Schritte, aber nicht die benannten Objekt-/Manifestzustände, Reihenfolge beim Crash zwischen Rename und SQLite-Commit, Leases und Garbage Collection. Eine verwaiste Datei ist beherrschbar; ein veröffentlichtes Manifest ohne Objekt oder eine zu früh entfernte gepinnte Datei nicht. **Liefern:** Zustandsautomat, persistente Journalfelder, idempotente Recovery-Tabelle für jeden Crashpunkt, Writer-/Reader-Pin-Lebensdauer, Lock/Lease-Fencing und Backup während gleichzeitiger Jobs. Offline-Fixture mit gezielten Unterbrechungen.

### F7 · Verträge für Kalender, Slots und Bybit-Seiten müssen konkret werden (A3/A4)

„Versionierter Kalender“ und „bestätigte Verfügbarkeit“ reichen nicht, wenn das Bybit-Spot-Raster historisch nicht belegbar ist. Bei unbekannter Listing-Epoche oder Ausfall ist `80 %` aus dem synthetischen Test nur Fixture-Wahrheit. **Liefern:** Kalenderquelle/Version und Geltung, erwartete Slots bei suspendiertem Instrument, Status unbekannter Slots, Endpunkt-Parameter und inklusive Grenzen, Seitenreihenfolge, Limit, identische Cursor, Teilseite und Korrekturabfrage. Das synthetische Orakel bleibt von realen Verfügbarkeitsbehauptungen getrennt.

### F8 · „Alle tatsächlich vorhandenen Felder“ braucht eine Pfad- und Typregel (A3/A5)

Rohbytes sichern ist noch kein auswählbarer Feldkatalog. Für unbekannte Array-Positionen, verschachtelte Werte, Typwechsel, null/fehlend und mehrere Schemas derselben Serie fehlt eine deterministische Feld-ID und Projektion. **Liefern:** versionierter Pfad-Encoder inklusive Arrayindex und Namensraum, Typkonfliktstatus, Sortierung, Decimal-/JSON-Kanonisierung, nachträgliche Reindizierung alter Rohobjekte ohne Providerkontakt. Test: neues Feld und Typwechsel bleiben roh, werden auswählbar oder begründet gesperrt; Teilprojektion beeinflusst keinen anderen Snapshot.

### F9 · Umfang und Ergebnisform der Analyseoperationen sind unterdefiniert (A6/A7)

`profile_get`, `compare_get`, `chart_get` und Jobmodus sind als Sammelzeilen beschrieben. Für schwache Codingmodelle fehlen konkrete Request-/Response-Schemas, Einheiten, Fensteraggregation und Fehlermeldung für 64 KiB MCP versus 1 MiB HTTP. `sample_get` mit Offset lässt ohne stabile Schlüssel-/Snapshotbindung driftende Zeilen zu. **Liefern:** pro ID Felder, Pflicht-/Optionalstatus, Standardwerte, Sortierung, Cursor statt instabilem Offset oder streng gepinntem Offset, Maximalwert, Interaktiv/Job-Schwelle und Beispiel-JSON in getrenntem Vertrag. Gleiche fachliche Metrik bei beiden Kanälen; Transportlimit darf nur Umfang der Antwort ändern, nie Wert oder Auswahl.

### F10 · CSV-Bestandsschutz und „Fertig“ auseinanderhalten (A0/A5/E8)

Der tatsächliche Verbraucher ist unbekannt. A0 sperrt Legacy korrekt ohne Nachweis, doch A8/E8 sprechen von Endabnahme; ohne Verbraucher kann E8 nicht grün sein. **Liefern:** Ampel je Profil, explizite „blockiert“-Gesamtabnahme bei fehlendem CSV-Nachweis, exakter Vergleichsmaßstab (semantisch/bytegleich) und Wiederaufnahmepunkt. Neue Ausgabeprofile dürfen unabhängig abgenommen werden; nie Legacy-Kompatibilität aus dem Root-Build ableiten. Die Wahl des separaten Moduls schützt die Bibliothek, belegt aber nicht die externe CSV-Nutzung.

### F11 · UI-Auswahl ohne Freitext braucht definierte Zeitkontrollen (A8)

`05-dashboard.md` verbietet freie Eingabe für Zeitraum; zugleich soll jeder erlaubte UTC-Bereich und frei gewählte Segmentdauer wählbar sein. **Liefern:** Kalender-/Zeitpicker für Start und exklusives Ende, feste oder konfigurierbare Dauer mit klaren Grenzen, Servervalidierung und Verhalten bei Zeitumstellung, ungeprüfter Historie, Lücken und mehr als einem Instrument. Browser-Tests für beliebigen erlaubten Bereich statt ausschließlich Presets.

### F12 · Reproduzierbarkeit und Eigentum von Analyse-Rezepten (A6)

Round one fordert gespeicherte Analyse-Rezepte mit Ergebnishash sowie kleine Ergebnisexporte. Round two erwähnt „Rezept speichern“ in der UI, aber `03-operationen.md` enthält keine entsprechende Operation oder Artefaktregel. **Liefern:** Operationen für Rezeptentwurf, Versionierung, Ausführung, Abruf und kleinen Ergebnisexport oder ausdrücklich über `curate_*`/`export_*` mappen. Akteur/Rechte, Eingabe-Snapshot, Metrikversion, Hash und Löschabhängigkeit festlegen.

### F13 · Messziele und Dependency-Entscheidung (A0/A6/A8)

DuckDB, Parquet-Writer, React/Radix/Tailwind, Lightweight Charts und ECharts sind plausible Entscheidungen, aber Versionen, Lizenzprüfung und Zielplattform erst später vorgesehen. **Liefern:** vor jeweiligem Implementierungspaket reproduzierbare Versions-/Lizenz-/Build-Entscheidung, Kriterien und dokumentierter Rückweg. A8-Messung umfasst ausdrücklich 1 Mio. Bars und 10.000 Einträge; bei Nichterreichen Profiling und dokumentierte Entscheidung statt stiller Änderung der Schwellen. Keine Leistungszusage vor Messung.

## Abdeckungsabgleich Round one

| Round-one-Anforderung | Round-two-Verankerung | Befund |
|---|---|---|
| Bestehender Client/CSV-Anschluss | 01, 06 A0/E8 | Konzeptionell ja; externer Verbraucher bleibt offen (F10) |
| Vollständiges Provider-Angebot, offener Status | 01/02, 06 A3/B1 | Statusmodell ja; Inventar-Scope und Abschlussbedingung fehlen (F3) |
| Vollständige Rohantwort, unbekannte Felder | 01/02, 04 | Speichern ja; Commit- und Feldpfadvertrag offen (F2/F8) |
| Historie, Backfill, Live, Revision | 02/03, 06 | Vorhanden; Bybit-Raster und as-of-Auswahl offen (F5/F7) |
| Dashboard, MCP, gemeinsame Regeln | 03/05, 06 A7/A8 | Ziel vorhanden; Paketfolge/Identität offen (F1/F4) |
| Metriken, Charts, Indikatoren | 04/05, 06 A6/A8 | Erste Definitionen vorhanden; API-Schemas fehlen (F9) |
| Kuration, Splits, ML, Export | 04, 06 E1/E6 | Enthalten; strenge Sichtbarkeit präzisieren (F5) |
| Pflege-Skill beim ersten Adapter | 06 A3 | Explizit enthalten; Plattform durch Auftrag festzulegen |
| Analyse-Rezepte und kleine Ergebnisexporte | 05; 03 nur indirekt | Operation/Artefakt fehlt (F12) |
| Löschvorschau, Backup, Speicher | 02/03/05, 06 E5/E7 | Vorhanden; Transaktions-/Bestätigungsweg offen (F4/F6) |

## Empfohlener nächster Planungsdurchgang

1. F1–F5 als verbindliche Entscheidungen in den jeweiligen Quelldokumenten ergänzen; Widersprüche nicht lediglich in diesem Audit stehen lassen.
2. Für A1–A8 eine Matrix `Paket → Operationen → Schemas → Fixture → Offline-/Live-Abnahme → Rückweg` aufnehmen. F6–F13 an der jeweiligen Paketgrenze konkretisieren.
3. Vor Übergabe an ein Codingmodell eine trockene Simulation von E1, E2, E4 und E8 anhand der alleinigen Dokumentation durchführen: Jede Eingabe, jeder Statuswechsel und jedes prüfbare Ergebnis muss benannt sein.
4. Eine Implementierung erst getrennt beauftragen. Dieser Audit ändert keine Planverträge automatisch.


## Auflösung des Audits · zweiter Planungsdurchgang

Die ursprünglichen Befunde oben bleiben als historische Auditspur erhalten. Die nachfolgenden Vertragspräzisierungen sind verbindliche Bestandteile von Round two; bei älterer verkürzter Darstellung gilt die jeweils explizite Präzisierung. Status „planerisch adressiert“ bedeutet nicht implementiert, getestet oder live verifiziert.

| Befund | Verbindlicher Ort | Nachweis bei Umsetzung |
|---|---|---|
| F1 | 03 Registry; 06 Paketmatrix | A1 Harness, A7 Parität |
| F2 | 01 Capture-Entscheidung; 02 Rohbeleg | A0 lokale Probe, A2 Crash-/Bodyfixtures |
| F3 | 01/02 Inventar; 06 A3/B1 | Quellenabschluss und getrennte Live-Status |
| F4 | 03 Sicherheitsvertrag; 05 Freigabekontrolle | A1/A7 Akteurs-, Widerrufs- und Löschtests |
| F5 | 02 asOf/v1; 04 ML-Sicht | A6/E6 Revision, Backfill, Split |
| F6 | 02 Journal und Pins | A2 Crashmatrix, Backup/Restore |
| F7 | 02 Kalender und Seitenvertrag | A3/A4 Grenzfixture und genehmigte Probe |
| F8 | 02 Feldidentität | A3/A5 Typwechsel, Reindex, Projektion |
| F9 | 03 Analysevertrag; 04 Grenzen | A5–A7 Schema-/Limit-/Paritätstests |
| F10 | 06 Abnahmestatus | A0/A5/E8 Verbrauchernachweis oder BLOCKED |
| F11 | 05 Zeitkontrollen | A8 Browser- und Servervalidierung |
| F12 | 03 Rezeptoperationen; 04 Ergebnisvertrag | A6 Hash, Replay, Export, Eigentum |
| F13 | 01 Dependency-Gate; 05 Messung; 06 Matrix | Paket-Builds, Lizenzentscheidung und A8 Messbericht |

Alle 13 Befunde sind planerisch adressiert. Die konkreten maschinenlesbaren Schemas, versionsgebundenen Dependency-Entscheidungen, Fixture-Ergebnisse und Providerbelege entstehen erst in den zugeordneten Umsetzungspaketen; sie werden nicht als bereits geliefert behauptet. Externe CSV-Verbraucher, zugelassene Live-Proben und Zielplattformnachweise können weiterhin blockieren. E1/E2/E4/E8 enthalten in 06 eine trockene Soll-Simulation. Keine Implementierungsfreigabe durch diesen Planungscommit.

## Aktualisierung nach Maintainer-Preflight

Das frühere Urteil zur Übergabereife beschreibt den damaligen Stand. Die fachliche Auflösung in [09](09-handoff-contract.md) definiert verbleibende Entscheidungen und sichere A0-Gates; ein ausdrücklich erteilter Gesamtauftrag kann innerhalb seines Umfangs entlang dieser Gates fortfahren. Test-, Live-, Dependency- und Verbrauchernachweise bleiben echte Umsetzungsergebnisse, keine behaupteten Planergebnisse.
