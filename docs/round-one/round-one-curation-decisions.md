# Round one · Entscheidungen und Vertiefung zur Datenkuration

Stand: 25. Dezember 2026. Nur Planung; kein Codeauftrag.

## Bestätigte Richtung

1. Die bestehende API-Generierung soll verlässlicher und nachvollziehbarer werden: Dokumentationsversion, generierte Methode, repräsentative Antwort, bekannte Typabweichung und begründeter Override gehören zusammen. Tatsächliche Fehler müssen einzeln belegt werden.
2. Live-Daten benötigen einen geplanten Weg für Wiederverbindung, Sequenzprüfung, Lückenanzeige und Nachbefüllung. Reconnect allein belegt keine verlustfreie Historie.
3. Der vorhandene CSV-Workflow einer nutzenden Anwendung bleibt funktionsfähig. Wie genau er die Daten anschließend verarbeitet, ist hier nicht verifiziert; vor einem Umbau müssen Ein- und Ausgabe, Dateinamen, Spalten, Reihenfolge, Wiederaufnahme und Verbraucher geprüft werden. Der neue Baukasten erweitert den bestehenden Client über zusätzliche, optierbare Bausteine. Kein stiller Austausch bestehender Schnittstellen oder Dateiformate.
4. Der Multi-Provider-Baukasten ist gewünschte Richtung. Integration und Paketgrenze bleiben offen; Bybit kann erster Adapter sein. Bestehende API-Client-Funktionen bleiben eigenständige Fähigkeiten.

## Weitere Ideen für das Datenbeschaffungsmonster

- **Abdeckungsplan:** Vor jedem Abruf Instrument, Quelle, Datenart, Auflösung und Zeitraum auf einem Raster darstellen; vollständige, fehlende, nicht verfügbare und noch ungeprüfte Bereiche unterscheiden.
- **Quellenbeobachtung:** Schema, Limits, Handelsstatus und Metadatenänderungen als zeitliche Ereignisse erfassen; alte Datensätze nicht rückwirkend mit heutiger Spezifikation deuten.
- **Mehrquellen-Abgleich:** Preise und Volumen mit jeweils eigener Preisart/Einheit vergleichen; Konflikte und Ausfälle sichtbar lassen und Fallback-Regeln explizit konfigurieren.
- **Korrektur statt Überschreiben:** Späte Kerzen, korrigierte Trades und geänderte Metadaten als Revisionen dokumentieren; veröffentlichten Datenstand reproduzierbar halten.
- **Forschungsfenster:** Zeitgleich verfügbare Kanäle per as-of-Join zusammenstellen; Veröffentlichungs- und Empfangsverzögerung als Daten führen.
- **Verfügbarkeitssimulation:** Für historische ML-Beispiele genau rekonstruieren, was zum damaligen Entscheidungszeitpunkt bekannt war.
- **Datenkarten:** Herkunft, Abdeckung, Qualitätsregeln, Lücken, Einheiten, Einschränkungen und Version pro Dataset automatisiert beschreiben.
- **Stichprobenprüfung:** Kleine repräsentative Ausschnitte und Grenzfälle (Tageswechsel, Listing, Volatilitätssprung, Reconnect) für menschliche Prüfung bereitstellen.
- **Kurationsprotokoll:** Jede Filterung, Ausschlussregel, Imputation und Normalisierung mit Anzahl betroffener Datensätze und Begründung ausweisen.
- **Speicherpolitik:** Rohdaten, normalisierte Events und abgeleitete Features nach expliziter Aufbewahrungsregel; Wiederbeschaffbarkeit und Speicheraufwand gegenüberstellen.

## ML-nützliche Ausgaben

- Rohes Ereignis-Dataset und daraus abgeleitete Features als getrennte, versionierte Produkte.
- Trainingsbeispiele mit Eingabezeit, Prognosehorizont, Zieldefinition und Kennzeichnung, ob das Ergebnis überhaupt beobachtbar ist.
- Chronologische Splits, Sperrabstände, Gruppierung über Instrumente und ein unangetasteter Endtest als exportierbare Metadaten; keine willkürliche Zufallsaufteilung als Vorgabe.
- Alternativen für Zeilen, Zeitfenster und Ereignisfolgen; Masken für echte Fehlwerte statt Nullwerte als stillschweigenden Ersatz.
- Provenienz jedes Beispiels bis zur Rohpartition und Transformationsversion; Dataset-Fingerprint und reproduzierbares Exportrezept.
- Statistiken über Klassenverteilung, Zeitabdeckung, fehlende Werte, Latenz, Liquidität, Regime und instrumentenübergreifende Überschneidungen.
- Labels und Entscheidungen als optionale, aufgabenbezogene Schicht; kein fest eingebautes Marktmodell.
- Export in Parquet/Arrow sowie CSV; HF-kompatible Ausgabe nur als zusätzlicher Adapter nach Definition der benötigten Schnittstelle.

## Nächste fachliche Klärung

Zuerst den unveränderten CSV-Vertrag und die konsumierende Anwendung inventarisieren; anschließend die beiden bestätigten Suite-Themen und eine minimale neue Datenlinie auf Papier beschreiben. Für die fachliche Priorität wäre eine Auswahl zwischen (a) historischer Beschaffung, (b) kontinuierlicher Live-Aufzeichnung oder (c) Dataset-Kuration hilfreich. Keine Implementierung vor gesondertem Auftrag.
