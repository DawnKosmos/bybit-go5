# 05 · Dashboard als lokale Arbeitsfläche

## Technische Wahl

React mit TypeScript strict und Vite als statischer Build. Einstieg über eine Mount-Funktion mit Zielcontainer und Konfiguration für API-Basis, Sitzung und Theme, Rückgabe einer Aufräumfunktion. Dieselbe App eigenständig über optionalen Go-http.Handler mit eingebetteten Assets unter frei wählbarem Basispfad. Bestehende Go-Nutzer benötigen weder Node noch Frontend. Keine CDNs, Telemetrie oder externen Schriftarten.

Radix UI für zugängliche Dialoge und Auswahlkomponenten, Tailwind CSS mit gekapselten Theme-Variablen, TanStack Query für Serverzustand, TanStack Table und Virtual für große Listen. Lightweight Charts für Kerzen, Volumen und Indikatoren. Apache ECharts modular nur für Heatmaps und statistische Diagramme. Beide erst beim Öffnen laden. Versionen und Lockfile beim späteren Build festschreiben, Lizenz, NOTICE und erforderliche sichtbare TradingView-Attribution vor Auslieferung prüfen. Scheitert die Einbettungs- oder Lizenzprüfung, ECharts auch für Kerzen gegen dieselben Tests prüfen. Keine doppelte Berechnung von Indikatoren.

## Gestaltung und Bedienung

Links schmale Navigation, oben persistente Auswahlleiste mit Quelle, Instrument, Datenstand, UTC-Fenster und Frische. Darunter eine dominante Arbeitsfläche. Rechts kontextabhängiger Inspektor für Belege, Einheiten, Einschränkungen oder Vorschau. Unten eine aufklappbare Jobleiste, die beim Navigieren erhalten bleibt. Ab 1280 px drei Bereiche mit 216 px Navigation und 320 px Inspektor, darunter Inspektor als Drawer, unter 768 px einspaltig mit kompaktem Auswahlblatt. Keine horizontal scrollende Gesamtseite.

Graphitfarbene Flächen, helle tabellarische Ziffern, Türkis für aktive Auswahl, Amber für Unsicherheit, Rot für Fehler. Positive und negative Marktrichtung zusätzlich durch Form oder Vorzeichen unterscheiden. Helles Theme über dieselben semantischen Tokens. 8-px-Abstandsraster, dezente Trennlinien, keine dekorativen Kennzahlen ohne Einheit oder Zeitraum. Fokus sichtbar, Dialogfokus zurückgeben, Tastaturnavigation, reduzierte Bewegung, WCAG-AA-Kontrast. Chartbefunde zusätzlich als begrenzte Text- oder Tabellenansicht.

| Ansicht | Primäre Aufgabe und nächste Aktion |
|---|---|
| Quellen und Märkte | Providerliste mit bedient/offen/blockiert und letztem Beleg. Markt, Instrumenthistorie, Datenart, Felder, Raster, Kosten und Zugang im Inspektor. Explizit aktualisieren oder zur Abdeckung |
| Abdeckung und Abruf | Zeitachse mit zwei Spuren für Quelle und Bestand je Serie. Schraffur für ungeprüft, Umriss für abrufbar, Lücken mit Dauer. Auswahl per Kalender und Brush. Plan zeigt Einsparung, Requests, Volumen, Reserven und Ausschlüsse. Getrennte Starts für Historie, Backfill und Live |
| Jobs | Phasen, bearbeitete Seiten, gültige Abdeckung, Budget, letzter Checkpoint, Retry-Zeit, Teilfehler. Pause, Fortsetzen und Abbrechen nur bei gültigem Zustand |
| Bestand und Qualität | Hierarchie Rohdaten → Events → Features → Datasets. Größen, Hashes, Abhängigkeiten, Feldprofil, Duplikate, Lücken, Revisionen. Befund öffnet denselben Bereich im Chart oder in der Kuration |
| Analyse und Metadaten | Metrikdefinition neben Wert, Verteilung, Latenz, Fehlwerte, Vergleich zweier Quellen oder Versionen mit gemeinsamer Zeitachse. Rezept speichern und kleines Ergebnis über Exportvorschau ausgeben |
| Chart | Große Kerzenfläche, synchrones Volumenpaneel, Indikatorauswahl, Fadenkreuz mit UTC, Revision, Herkunft und Einheit. Trades nur bei vorhandener Serie. Vergleich als synchrones zweites Paneel bei anderer Einheit |
| Kuration und Dataset | Ausgangsbestand links, geordnete Schritte mittig, Vorher/Nachher rechts. Separates Exportfenster, Feldauswahl, Teilsegmente, Splits, Qualitätsschwelle, Format, Manifestvorschau und explizite Publikation |
| Verwaltung | Roh-, abgeleitete und geteilte Bytes, Reserven, Backupstand, Abhängigkeiten und Löschwirkung. Gesperrte Aktion erklärt jede Referenz. Bestätigung getrennt von Vorschau |
| Wartung | Dokumentationsdiff, betroffene Fähigkeiten, letzte Probe, Diagnose, Einschränkungen, Review und Wiederholungsnachweis |

## Interaktionsvertrag

Nur kaskadierende ID-Auswahl aus Discovery oder lokalem Bestand. Suche filtert vorhandene Optionen. Keine Freitexteingabe für Provider, Instrument, Intervall, Zeitraum oder Felder; Zeitpicker und Stepper gemäß nachfolgendem Zeitvertrag. Bei Elternwechsel unvereinbare Folgeauswahl und alte Vorschau verwerfen. Historische lokale Daten bei gestörter Quelle weiter anbieten. Standardmäßig zusammenhängende Bereiche, über Lücken nur mit bewusster Wahl. Fehlende Berechtigung und fehlende Providerfähigkeit unterschiedlich erklären.

Abfrage-Schlüssel enthalten Akteur, Snapshot, Auswahl, Zeitachse, Raster und Rezeptversion. Späte Antworten nach Wechsel verwerfen. Bei neuer Revision Hinweis mit explizitem Wechsel, kein Sprung im laufenden Vergleich. Polling nur bei sichtbaren aktiven Jobs alle zwei Sekunden, sonst aus. Start und Refresh laden nur lokale Metadaten. Zustände Laden, leer, ungeprüft, veraltet, eingeschränkt, offline, partiell und Fehler mit jeweils passender Aktion prüfen.

Chart fordert sichtbaren Ausschnitt plus maximal 10 % Rand innerhalb des Budgets an. Zoom nach 150 ms Ruhe, ältere Anfrage abbrechen. Bei zu vielen Punkten serverseitig geeignetes gröberes Raster vorschlagen und anzeigen. OHLC nach Fachregel aggregieren, keine Ausdünnung durch jeden n-ten Wert. Lücken trennen Linien und bleiben auch in Teilbuckets markiert. Indikatorraster explizit anzeigen, native Berechnung und Anzeigeaggregation unterscheiden. Live nur nach ausdrücklichem Start, vorläufige Bar erkennbar. Zoom und Seitennavigation lösen keinen Providerabruf aus.

## Messentscheidung vor Freigabe

Feste Referenzmaschine und Browser dokumentieren. Lokaler Bestand mit einer Million Bars, 100 Instrumentoptionen und 10.000 Katalogeinträgen, getrennte Kalt- und Warmläufe. Ziel nach 30 warmen Wiederholungen p95 für sichtbaren Chartwechsel unter 500 ms und lokale Auswahlreaktion unter 100 ms. Erster bedienbarer Bildschirm kalt unter 2 s als Ziel. Netzwerkmitschnitt prüft Antwortgrenzen und fehlende Fremdaufrufe. Zehn Mount/Unmount-Zyklen ohne verbleibende Listener, Timer oder Chartinstanzen. Bei Verfehlung Serverzeit, Transfer und Rendering separat messen. Erst dann Bibliothek wechseln.

## Zeit- und Freigabekontrollen (F4/F11/F13)

Start und exklusives Ende über UTC-Kalender mit numerischen, begrenzten Stunden-/Minuten-/Sekunden-Steppern und bestätigter Rasterauswahl, keine freie Datumstexteingabe nötig. UTC ausdrücklich anzeigen, keine lokale DST-Umrechnung. Beliebige serverseitig zulässige Zeitgrenzen auch außerhalb Presets per Picker; Standard letzte belegte zusammenhängende Periode. Browser-Brush synchronisiert Picker, snappt nur mit sichtbarer Bestätigung. Segmentdauer Auswahl PT1M/PT1H/P1D/P1W/P1M sowie konfigurierter positiver ganzzahliger Multiplikator 1–1000; maximal 10.000 Segmente pro Plan, kein stilles Abschneiden, kompatibles Quellraster serverseitig validieren. Letztes Teilsegment markieren; Überlappung nur explizites Rezept. Mehrere Instrumente: gemeinsame UTC-Auswahl, pro Serie separate Verfügbarkeit, keine implizite Schnittmenge; unbekannte Zeiten schraffiert, Lücken bestätigt wählen, ungeklärte Remote-Bereiche nicht automatisch abrufen. Serverfehler zeigen gültige Alternativen, Vorschau bei jeder Änderung verwerfen.

Löschvorschau und Status in UI; eigentliche unabhängige Betreiberfreigabe ausschließlich gemäß 03 über separaten lokalen Kontrollkanal. Ohne getrennte OS-Identität Löschaktion gesperrt und klar begründet. Tests beliebiger nicht voreingestellter UTC-Zeitraum, DST-Wechseltag, Monatsende, unterschiedliche Instrumenthistorien, Teilsegment, ungültiges Raster und stale Vorschau.

Messbericht A8 verwendet die oben definierte Million Bars und 10.000 Katalogeinträge tatsächlich, keine verkleinerte Ersatzfixture. Maschinen-/Browserkonfiguration, Buildhash, Rohmesswerte, p95-Methode (Nearest Rank), Kaltstart sowie Warmmessungen dokumentieren. Zielverfehlung blockiert Leistungsabnahme bis Profiling und ausdrücklicher Entscheidung, Schwellen nicht eigenmächtig senken. Dependency-Gate aus 01 vor Frontendimplementierung.

## Kontextbezogene Fachhilfe

Bei Änderungen an einer Dashboard-Ansicht prüfen, ob angezeigte Märkte,
Handelsbesonderheiten, Indikatoren und deren Parameter bereits eine passende
Erklärung haben. Fehlende Erklärungen in der jeweils bearbeiteten Ansicht
ergänzen. Erklärungen gehören direkt an den Wert, Namen oder Regler, auf
den sie sich beziehen. Kurze Besonderheiten bleiben sichtbar. Ausführliche
Erklärungen stehen hinter einem kleinen Fragezeichen und sind per Hover,
Tastaturfokus und Tippen erreichbar. OHLC- und Kerzen-Grundlagen sind
vorausgesetzt. Inhalte ohne sichtbares Gegenstück werden nicht vorab erklärt.

- **Märkte und Instrumente.** Marktart, Preis- und Mengeneinheiten, Handelsplatz,
  Handelsbedingungen und Datenbesonderheiten anhand der Originalquelle prüfen.
  Bei instrumentabhängigen Werten die Provider-Metadaten verwenden und
  fehlende Angaben als solche ausweisen. Bei Volumen und ähnlichen Werten
  die Reichweite der Quelle kenntlich machen.
- **Indikatoren und Parameter.** Zweck, Eingabedaten, Einheit, zulässigen Bereich,
  Wirkung einer Änderung und relevante Voraussetzungen erklären. Angaben gegen
  die tatsächlich eingesetzte, versionierte Berechnung samt Validierung prüfen.
  Bei einem gerasterten Zeitfenster die Zahl der Perioden vom Zeitumfang
  unterscheiden. Datenlücken und Aufwärmphase erläutern, wenn sie die
  Anzeige beeinflussen.
- **Quellenprüfung.** Bei jeder Einführung oder Überarbeitung Originalquellen
  prüfen und den Bezug festhalten. Für Bybit-Spot sind das insbesondere die
  [Instrument-Metadaten](https://bybit-exchange.github.io/docs/v5/market/instrument)
  und die [Kline-Felddefinitionen](https://bybit-exchange.github.io/docs/v5/market/kline).
  Für die SMA im Dashboard gilt die [implementierte SMA-Version](../../marketdata/compute/sma.go), für Analysemetriken die [Metrikberechnung](../../marketdata/compute/quality.go).
  Für den Devisen-Kassamarkt ist die [BIS-Primäranalyse zur Marktstruktur](https://www.bis.org/publications/qr-202512/fx-trade-execution-landscape-through-prism-2025-bis-triennial-survey)
  die Referenz für die dezentrale Erfassung von Volumen.
