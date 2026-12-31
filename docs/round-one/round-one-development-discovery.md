# Round one · Provider-Recherche als Teil der Entwicklung

Stand: 25. Dezember 2026. Nur Planungsregel; kein Codeauftrag.

Die Provider-Karte ist ein Startpunkt, keine abschließende Vorabrecherche. Bei der späteren Entwicklung prüft der Codingagent je Provider die aktuelle offizielle API-Dokumentation und, falls vorhanden und zugänglich, offizielle MCP- oder andere maschinenlesbare Schnittstellen. Er liest Fähigkeitsangaben aus, fragt zulässige Beispielinstrumente und Zeitfenster ab, prüft Antworten, Fehlermeldungen, Paginierung, Authentifizierung, Limits und Zeitsemantik und arbeitet iterativ, bis der abstrakte Adapter seine zugesagten Fähigkeiten tatsächlich bedient und das Dashboard ausschließlich bestätigte auswählbare Kombinationen anbietet.

Die Nachweise werden je Fähigkeit dokumentiert: Primärquelle und Versionsstand, verwendeter Zugangsweg, erwartete und beobachtete Antwort, verfügbare Datenarten/Intervalle/Zeiträume, Fehlerfälle, Qualitäts- und Vollständigkeitsprüfung. Dokumentiert, live beobachtet und nicht verfügbar werden getrennt markiert. Nicht erreichbare oder eingeschränkte Anbieter werden nicht als fertig ausgegeben; keine Behauptung universeller Vollständigkeit über unbekannte Symbole, Regionen oder Zeiten. Bei gesperrtem Zugang, erforderlicher Registrierung oder Kosten wird die Grenze gemeldet und der betreffende Adapter bleibt partiell.

Der spätere Codingauftrag muss den Ausführungsort und zulässige externe Abrufe benennen. Dieser Plan startet selbst weder Netzabfragen bei Providern noch Tests. Bestehende Client-Schnittstellen und CSV-Verbraucher bleiben kompatibel, solange eine spätere ausdrückliche Entscheidung keine Migration vorsieht.

## Verbleibende fachliche Lücken

1. **Vollständig bedeutet was?** Unterstützt ein Adapter alle dokumentierten Datenarten eines Providers oder nur deklarierte Fähigkeiten mit nachgewiesenen Beispielen? Vorschlag: vollständige, explizit deklarierte Capability-Verträge; keine pauschale Anbieter-Vollständigkeit.
2. **Discovery gegen Historie:** Ein aktuell gelistetes Symbol beweist nicht seine historische Datenabdeckung. Dashboard braucht eine je Zeitraum und Auflösung überprüfte Verfügbarkeitsantwort mit Unsicherheit.
3. **Speicherwahrheit:** Parquet-Dateien plus Katalog benötigen konsistente Versionen, Wiederherstellung und Löschfolgen; PostgreSQL ist optional, aber kein automatischer Ersatz für Datenpartitionen.
4. **Kosten und Zugang:** Nur freie, schlüssellose Quellen oder auch kostenlose Registrierung, Requester-Pays und bezahlte Optionen? Vorgabe für Freigabe und Budget fehlt.
5. **Mehrnutzer und Rechte:** Wer darf Abrufe auslösen, kuratieren, löschen oder Exporte sehen? Lokal allein oder mit mehreren Nutzern?
6. **Zeitbegriff für Dataset-Scheiben:** „1m“ ist mehrdeutig (Minute oder Monat); UTC/Kalendergrenzen, Überlappungen und unvollständige letzte Partition müssen definiert werden.
7. **Datenhaltedauer:** „Alle jemals gezogenen Daten“ kann Speicher erschöpfen; Anzeige, Backup, Retention und Löschschutz müssen abgestimmt sein.
8. **Frontend-Einbettung:** Gewünschte Integrationsform (Go-Handler, eingebettete HTML-Komponente, HTTP-API oder anderes Frontend) und Auth-Grenze sind noch offen.
9. **Live-Rekonstruktion:** Orderbuch-Deltas ohne vollständigen Snapshot und lückenlose Sequenz dürfen nicht als vollständiger Zustand gelten.
10. **ML-Verträge:** Allgemeine Exporte versus konkrete Label-/Split-Rezepte; Zeitverfügbarkeit, Embargo, Imputation und Revisionen brauchen festes Metadatenschema.

Diese Fragen blockieren die Dokumentation nicht. Sie sind Entscheidungen vor oder während eines ausdrücklich beauftragten Implementierungsabschnitts.
