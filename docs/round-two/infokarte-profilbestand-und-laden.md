# Instrumentkarte · Profilbestand und zwei Ladeaktionen

Planungsstand 30.12.2026 · geprüft gegen 925ac911 auf dev/provider-adapters

## Auftrag und Grenzen

Die manuelle Exportsteuerung über Profil und Feldauswahl bleibt erhalten. Das gewählte Profil bestimmt sowohl den oben angezeigten Bestand als auch das Speicherziel. Genau zwei Ladeaktionen schließen den gesamten Vorgang ab. Zeitraum und Intervall bleiben wie bisher bedienbar.

Dieser Plan konkretisiert [den bisherigen Fixplan](infokarte-unbekannt-fixplan.md) für die Instrumentkarte. Bei abweichenden Aussagen zu Profil, Bestand, Vorschau und Aktionen gilt dieses Dokument. Andere Ansichten, bestehende externe Schnittstellen und fremde Profile unverändert lassen. Keine globale Entfernung von Exportfunktionen, keine automatische Migration oder Löschung alter Bestände.

## Zielbild von oben nach unten

1. Symbol, Klarname, verständlicher Handelsstatus, Produktbeschreibung und Quellen.
2. Bestehende Zeit- und Intervallwahl.
3. Manuelle Profilwahl mit parquet, new-csv und ml-parquet. Den aktiven Profilnamen auch am Bestandsbalken zeigen.
4. Bestandsbalken für den gewählten Zeitraum mit vorhandenen, erwarteten und fehlenden Datensätzen, soweit bestimmbar.
5. Eine gemeinsame Feldliste mit Auswahl, Belegung, Einheit und kontextbezogener Hilfe.
6. **Fehlende Daten laden** und **Vollständig laden**.
7. Fortschritt, Ergebnis und gegebenenfalls konkrete Fehler direkt darunter.

Separate Vorschau, Speicherung, Dateidownload und manuelle Snapshot-Auswahl entfallen in dieser Karte. Interne Prüfungen, Berechtigungen und notwendige Planungsschritte bleiben erhalten.

## Arbeitsfolge für den Coding-Agenten

Je Schritt zuerst den bestehenden Weg verfolgen, dann die kleinste erforderliche Änderung vornehmen und das genannte Ergebnis prüfen. Alle Pfade ab marketdata/. Die genannten Dateien sind Einstiegspunkte. Verantwortlichkeiten nach fachlicher Aufgabe trennen und gemeinsame Logik wiederverwenden.

### 1 · Profil und Bestand im Backend verbinden

In app/catalog.go, app/export_handlers.go, outputs/export.go und storage/export_plans.go den Weg vom Profil zum dauerhaft gespeicherten Ergebnis prüfen. Für jedes Profil klären, wie Ziel, veröffentlichter Stand, Zeitbereich und Feldschema eindeutig ermittelt werden. Ein Formatname allein identifiziert noch keinen Bestand.

- Die Abfrage an den berechtigten Katalog, Anbieter, Markt, Instrument, Datenreihe, Intervall, Zeitraum und das gewählte Profil einschließlich relevanter Profilparameter binden. Bestehende Zeitgrenzen und UTC-Konventionen übernehmen.
- Nur tatsächlich lesbare, erfolgreich gespeicherte Ergebnisse dieses Ziels zählen. Ein Abrufjob, Rohdaten-Snapshot, Exportplan oder Treffer in einem anderen Profil belegt keinen Zielbestand. Einen vorhandenen Index nur verwenden, wenn er den gespeicherten Stand zuverlässig abbildet.
- Überlappende Exporte nach dem fachlichen Datensatzschlüssel zusammenführen. Wiederholte Exporte dürfen die Anzahl nicht erhöhen. Bei abweichender Profilstruktur die Zuordnung zur angefragten Reihe prüfen.
- Fehlt einem Profil heute ein dauerhaft abfragbares Ziel, zuerst die Zuordnung und Bestandsabfrage ergänzen. Bis dahin den konkreten Grund anzeigen und abhängige Aktionen sperren. Niemals auf Standard-Parquet ausweichen.
- Als Ergebnis den geprüften Zielstand, vorhandene Datensätze, belegte Zeitbereiche, bestätigte Lücken, Feldbelegung und gegebenenfalls die Ursache fehlender Messwerte bereitstellen. Erwartungsmenge nur aus bestätigten Handelszeiten, Intervall und gültigem Produktzeitraum ableiten.

**Prüfung** · Dieselbe Reihe im selben Zeitraum mit unterschiedlichen Beständen in drei Profilen liefert drei unabhängige Ergebnisse. Rohdaten allein ergeben keinen gespeicherten Profilbestand.

### 2 · Profilwechsel und Bestandsbalken

Unter dashboard/src/components/infocard/ bei InfoCard.tsx, InfoActions.tsx, StockBar.tsx, FieldPresence.tsx und model.ts beginnen. Die bisher lokale Profilwahl für Anzeige und Aktionen gemeinsam verfügbar machen. snapshots_list, coverage_get und quality_get nur dort als Beleg verwenden, wo sie den gewählten Zielstand tatsächlich messen.

- Beim Öffnen und bei jeder relevanten Auswahländerung den Bestand zur Laufzeit prüfen. Profil und übrige Auswahl vollständig in Abfrageschlüssel und Aktionsbindung aufnehmen.
- Beim Wechsel sofort auf „Bestand wird geprüft“ umstellen. Verspätete Antworten der vorherigen Auswahl ignorieren. Alte Werte nach fehlgeschlagener Aktualisierung als veraltet markieren.
- Erfolgreich geprüft und leer ergibt „Kein Bestand im gewählten Profil“. Bei Teilbestand Zahlen und bestätigte Lücken zeigen. Vollständigkeit nur bei belegter Sollmenge ausweisen. Zeit vor Handelsbeginn gesondert darstellen.
- Bei unklarer Sollmenge die bekannte Istmenge und den konkreten Grund zeigen. Bei Lesefehlern die betroffene Quelle und Ursache nennen. Weder Fehler noch fehlende Messungen als Nullbestand ausgeben. Keine pauschalen Texte „Bestand unbekannt“ oder „Belegung unbekannt“.
- Aktionen nur freigeben, wenn ihre Voraussetzungen für die aktuelle Auswahl erfüllt sind. Eine unbestimmbare Differenz darf keinen stillen Vollabruf auslösen.

**Prüfung** · Schnell von A nach B wechseln und Antwort A zuletzt eintreffen lassen. Balken, Felder und Ladeziel bleiben bei B.

### 3 · Feldangebot und Belegung zusammenführen

In actiongates.ts die starre Vorauswahl DEFAULT_FIELDS prüfen. Die Felddefinition aus dem Adapter für das konkrete Produkt und die konkrete Datenart ableiten. Die Speicherfähigkeit des Profils separat prüfen.

- Alle vom Produkt angebotenen Felder einschließlich Besonderheiten berücksichtigen. Nicht angebotene Felder ausblenden. Bei Profilbeschränkungen den Grund direkt am betroffenen Feld zeigen. Keine stille Auslassung beim Schreiben.
- Turnover beim ersten Öffnen standardmäßig auswählen, sofern unterstützt und speicherbar. Bewusste Abwahl bei einer erneuten Bestandsabfrage respektieren. Erforderliche Schlüssel automatisch sichern.
- [Bybit V5 Get Kline](https://bybit-exchange.github.io/docs/v5/market/kline) als Originalquelle für Turnover verwenden. Einheit je Markt prüfen. Die Feldliste regulärer Handelskerzen nicht auf andere Datenarten übertragen.
- Je Feld gültig belegte Werte im Verhältnis zu vorhandenen eindeutigen Datensätzen zeigen. Null als gültigen Zahlenwert respektieren. Fehlende Spalte, fehlende Einzelwerte, leeren Bestand und fehlgeschlagene Messung unterscheiden.

**Prüfung** · Bei zehn vorhandenen Zeilen und acht Turnover-Werten zeigt der Balken zehn Zeilen, das Feld 8/10. Zwei fehlende Werte bleiben nachladbar.

### 4 · Beide Aktionen über denselben Ablauf führen

In InfoActions.tsx, ActionSections.tsx, actiongates.ts und exportflow.ts die vorhandenen Abruf- und Exportwege verbinden. Die Auswahl beim Start einschließlich Zielstand festhalten. Nur die Strategie unterscheidet sich.

| Aktion | Verbindliches Verhalten |
|---|---|
| Fehlende Daten laden | Fehlende Datensätze und fehlende Werte ausgewählter Felder ergänzen. Gültige vorhandene Werte erhalten. Bei vollständiger Auswahl keinen Abruf starten. |
| Vollständig laden | Den gesamten gewählten Zeitraum für die ausgewählten Felder frisch beim Anbieter abrufen, auch bei vollständigem Bestand. Geprüfte Werte im gewählten Ziel erneuern. |

1. Serverseitig Ziel, Berechtigungen, Felder und Zeitraum prüfen. Bei Differenzladung vorhandene geeignete Rohdaten für fehlende Zielwerte nutzen und verbleibende Lücken beim Anbieter abrufen.
2. Ergebnisse prüfen und mit dem Zielbestand zusammenführen. Nicht ausgewählte Felder, andere Zeiträume, Instrumente und Profile erhalten. Bei gröberen Anbieterantworten nur den beauftragten Ausschnitt übernehmen.
3. Änderungen erst nach erfolgreicher Prüfung konsistent veröffentlichen. Bei konkurrierendem Zielwechsel neu prüfen. Abbruch, Teilantwort oder Fehler dürfen keinen gültigen Bestand vernichten. Offene Lücken ausweisen und keinen vollständigen Erfolg melden.
4. Doppelstart verhindern. Fortschritt an den gestarteten Auftrag binden. Erfolg erst nach bestätigter Speicherung melden und anschließend Balken und Feldbelegung aus dem Ziel neu lesen.

**Prüfung** · Beide Aktionen mehrfach ausführen. Keine Duplikate, keine Änderung außerhalb der Auswahl. Einen Schreibfehler simulieren und den alten Stand erneut lesen.

### 5 · Produktwissen direkt an der Karte

In InfoCard.tsx und der vorhandenen Kontexthilfe die technischen Kennungen aus der Hauptansicht nehmen. „Trading“ als „Handel aktiv“ anzeigen. Interne ID und Version nur bei fachlichem Nutzen in den Details erklären.

- Im Kopf kurz erklären, was tatsächlich gehandelt wird. Bei Krypto Projekt und Funktion, bei Aktien Unternehmen und Geschäft, bei Rohstoffen Ressource und Verwendung, bei Derivaten Basiswert und Vertragsmechanik erklären.
- Zuordnung über die eindeutige Produktidentität absichern. Emittenten-, Projekt- und Börsenquellen bevorzugen. Bei Rohstoffen ergänzend einen passenden Wikipedia-Link anbieten. Keine Zuordnung allein durch ähnlich geschriebene Symbole.
- Nur sichtbare Besonderheiten, Parameter und Einheiten erklären. Kleine Fragezeichen direkt am Bezugselement per Hover, Tastatur und Berührung zugänglich machen. Keine allgemeine Kerzeneinführung.
- Fehlt eine verifizierte Beschreibung, nur gesicherte Produktinformationen zeigen und die redaktionelle Lücke benennen. Quellen bei jeder Erweiterung prüfen.

**Prüfung** · Zwei Produkte mit verschiedener Marktart zeigen jeweils passende Beschreibungen, Quellen, Einheiten und Feldangebote.

## Abschließende Abnahme

Mit reproduzierbaren Testbeständen und den bestehenden Backend- und Dashboard-Tests prüfen. Zusätzlich Dashboard bauen und die tatsächlich eingebundene Karte durchspielen.

| Ausgangslage | Erwartetes Ergebnis |
|---|---|
| A hat 10 von 10 Zeilen, B hat 6, C ist leer | Profilwechsel zeigt 10, 6 und 0. Laden in B verändert weder A noch C. |
| B hat 6 Zeilen, davon 2 ohne ausgewählten Turnover | Differenzladung ergänzt 4 Zeilen und 2 Einzelwerte. Erneuter Lauf benötigt keinen Abruf. |
| Anbieter liefert korrigierte Werte | Vollständig laden aktualisiert nur die Auswahl. Ungewählte Werte und angrenzende Zeiträume bleiben erhalten. |
| Produkt ohne Turnover, mit Sonderfeld | Turnover fehlt in der Liste. Das Sonderfeld wird korrekt angeboten. |
| Lesefehler, unbekannter Handelsbeginn oder verspätete Antwort | Ursache und belegbare Werte bleiben unterscheidbar. Keine falsche Null, Prozentzahl oder Profilzuordnung. |
| Abruf bricht ab oder Schreiben scheitert | Alter gültiger Bestand bleibt lesbar. Kein falscher Erfolg. |
| Karte nach erfolgreichem Laden erneut öffnen | Anzeige entspricht dem dauerhaft gespeicherten Profilbestand auch nach Neustart. |

Bei Übergabe geprüfte Profile, Testergebnisse und verbleibende Einschränkungen nennen. Simulierte Anbietertests und echte Anbieterabrufe getrennt ausweisen.
