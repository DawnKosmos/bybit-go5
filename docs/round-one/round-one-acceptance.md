# Round one · Gesamtabnahme des Datenbaukastens

Stand: 25. Dezember 2026. Nur Planungsdokumentation; kein Codeauftrag. Diese Abnahmekriterien verbinden die bereits dokumentierten Backend-, Dashboard-, MCP-, Analyse- und Pflegeanforderungen.

## Durchgängiger Beispielablauf

Ein öffentlich zugänglicher Provider und ein tatsächlich verfügbares Instrument werden über Discovery ausgewählt. Der Ablauf plant einen historischen Abruf, zeigt Grenzen und vorhandene Daten an, beschafft nur fehlende Bereiche, speichert sämtliche gelieferten Felder und Metadaten, erstellt Qualitätsbefund und Katalogeintrag, führt eine begrenzte Analyse aus, zeigt den Zeitraum im Chart samt registriertem Indikator, erzeugt einen kleineren Dataset-Export mit gewählten Feldern und reproduziert diesen aus dem gespeicherten Bestand ohne erneuten Provider-Abruf. Quellen, Zeitsemantik, Dataset-Version, Transformationsrezept und Ergebnis sind nachprüfbar.

## Gleichheit der Zugänge

Für denselben Datenstand und dieselben Parameter zeigen Dashboard und MCP dieselben auswählbaren Fähigkeiten, vorhandenen Bereiche, Qualitätsmetriken, Kurationsvorschauen und Exportergebnisse. Jobs aus beiden Zugängen erscheinen in derselben Jobübersicht. Toolantworten enthalten kompakte Metadaten und begrenzte Abfrageergebnisse, niemals ganze Datasets. Autorisierung, Limits, Löschschutz und Auditspur gelten identisch.

## Bestehender CSV-Anschluss

Vor Änderungen wird der tatsächlich vorhandene CSV-Verbraucher inventarisiert: Dateinamen, Spalten, Reihenfolge, Zeitformat, Zahlenformat, Vollständigkeitsregeln und Wiederaufnahme. Die Abnahme zeigt, dass dieser unverändert weiterarbeitet oder eine ausdrücklich beschlossene Migration samt Nachweis vorliegt. Neue Parquet-, DB- und ML-Ausgaben dürfen ihn nicht stillschweigend brechen.

## Fehler- und Verwaltungsfälle

- Fehlende Kerzen oder Felder werden als Lücken ausgewiesen; unabhängige Datenreihen und Exporte laufen weiter. Ein Export mit selbst festgelegtem Qualitätsminimum darf gezielt scheitern.
- Provider-Ausfall, Limit, API-Änderung und unterbrochener Live-Stream erzeugen nachvollziehbare Zustände und Wiederaufnahmepunkte. Der Pflegeskill verknüpft Diagnose, Primärdokumentation und betroffene Fähigkeiten.
- Die Löschvorschau zeigt abhängige Datasets und Speicherwirkung. Geschützte Referenzen verhindern unbemerkte Löschung; bestätigte Löschungen sind auditierbar. Ein wiederholter Abruf nach bewusster Löschung wird nicht fälschlich als bereits vorhanden behandelt.
- Korrekturen und verspätete Daten ändern einen früher veröffentlichten Dataset-Fingerprint nicht rückwirkend; neue Versionen werden kenntlich.
- Ein Chart und ein Analyseergebnis nutzen denselben gewählten Datenstand und markieren Datenlücken und Revisionen gleich.

Diese Kriterien sind fachlich. Konkrete Provider, Beispielzeiträume, Datenvolumen und technische Prüfverfahren wählt der später ausdrücklich beauftragte Entwicklungsabschnitt anhand der real verfügbaren Daten.
