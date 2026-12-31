# Round one · Präzisierung: vollständige Provider-Abbildung und vollständiger Rohbestand

Stand: 25. Dezember 2026. Diese Entscheidung ersetzt abweichende Formulierungen in früheren Round-one-Plänen. Nur Dokumentation; kein Codeauftrag.

## Vollständig

Der spätere Codingagent ermittelt über Internet, offizielle API-Dokumentation und verfügbare maschinenlesbare Schnittstellen, welche Marktdaten und Datenzugänge ein ausgewählter Provider anbietet. Diese Angebote sollen vollständig im Provider-Adapter und in der Dashboard-Auswahl abgebildet werden: Datenfamilien, Märkte, Instrumente, Intervalle, Felder, Abrufwege, Grenzen und Discovery. Eine Teilimplementierung ist als unvollständig auszuweisen; unerreichbare, nicht prüfbare oder zugangsbeschränkte Fähigkeiten mit Begründung sichtbar halten. Der Pflegeskill verfolgt Änderungen daran.

„Vollständig“ bedeutet **nicht**, dass historische Daten ohne Lücken vorliegen müssen. Fehlende Kerzen, nicht verfügbare Instrumente oder verspätete Kanäle sind sichtbare Eigenschaften der jeweiligen Datenreihe. Eine lückenhafte Reihe blockiert andere Datenarten, Provider, Exporte und Abrufjobs nicht. Ein konkretes Dataset darf trotzdem eine bewusst gewählte Mindestqualität verlangen; diese Regel gilt nur für diesen Export und verändert nicht den Bestand.

## Eingang und Speicherung

Von jeder tatsächlich empfangenen Providerantwort werden alle gelieferten fachlichen Datenfelder und Metadaten aufgenommen. Auch provider-spezifische oder künftig unbekannte Felder müssen verlustfrei erhalten und später zugeordnet werden können. Normalisierte Kernfelder ergänzen den Rohbestand, ersetzen ihn nicht. Doppelte Abrufe vermeiden, aber Revisionen, Lücken, Zeitstempel, Herkunft und Schemaänderungen erhalten. Der Backend-Katalog bewahrt alle gezogenen Daten dauerhaft als gewünschte Standardeinstellung, bis eine ausdrücklich ausgelöste Verwaltungsaktion sie löscht; Speicherbedarf, Backup und Ausfall sind sichtbar.

## Ausgabe und Dashboard

Der Ausgabe-Adapter erlaubt pro Dataset eine Auswahl aus **allen tatsächlich vorhandenen Feldern**: etwa Open, High, Low, Close, Volumen, Turnover und weitere Providerwerte. Felder können abgewählt werden, ohne Rohdaten zu löschen. Abgeleitete Werte und Labels sind gesondert kenntlich. Das Dashboard lädt Auswahloptionen aus Provider-Discovery und lokalem Schema-/Datenkatalog; es zeigt beobachtete, dokumentierte und vorübergehend nicht erreichbare Möglichkeiten getrennt. Keine freie Texteingabe für Provider, Instrument, Zeitraum, Granularität oder Feldnamen.

## Abnahmekriterien für später

- Ein nachweisbares Inventar der angebotenen Marktdatenfähigkeiten je Provider mit Quelle und Stand; jede Fähigkeit hat Status: bedient, blockiert mit Grund oder offen.
- Ein abgerufener Datensatz behält sämtliche gelieferten Felder und Metadaten im Backend, auch wenn ein Export nur eine Teilmenge enthält.
- Lücken und nicht verfügbare Teilmengen sind markiert und verhindern nicht den unabhängigen Bezug anderer Daten.
- Feldselektion im Export verändert weder Rohbestand noch andere Datasets.
- Eine API-Änderung kann über den Pflegeskill in Fähigkeitsinventar, Adapter, Dashboard und exportierte Schemas nachverfolgt werden.
