# 09 · Verbindliche Übergabe- und Entscheidungsverträge

Ergänzung zu 01–06 aufgrund des Maintainer-Preflights 08. Kein Codingauftrag. Normativ für die fachliche Umsetzung; historische Aussagen in 07/08 bleiben Befunde zum damaligen Stand. Betriebsfreigaben, konkrete Hostzustände und tatsächlich erzielte Testergebnisse bleiben außerhalb dieses Planungsdokuments.

## 1 · Abschluss des Planungsumfangs

Ein vollständiger Plan ist ein vollständiger Entscheidungs- und Abnahmevertrag, nicht bereits die Software. Die nachfolgenden Defaults und Verzweigungen sind verbindlich; A0 ermittelt Tatsachen, A1 materialisiert die fachlich vorgegebenen Schemas, spätere Pakete implementieren und beweisen diese. Keine erneute Architekturplanung durch den Codingagenten. Ein ausdrücklich erteilter Gesamtauftrag A0–A8 darf entlang der Paketgates fortschreiten, ohne nochmals eine Paketbeauftragung einzuholen; ein Teilauftrag endet am eigenen Paket. Ein blockierter Teilpfad sperrt seine Abhängigkeiten, nicht unabhängige freigegebene Arbeit. B1/B2 bleiben separate Erweiterungsaufträge, sofern nicht ausdrücklich im Gesamtauftrag enthalten. Keine Freigabe für Netz, Veröffentlichung, Rechteerweiterung oder Handel aus einem Codingauftrag ableiten.

## 2 · Baselinevertrag und sichere Nachweisführung (A0-R1–R4)

| Befund | Verbindliche Entscheidung | Abnahme / Rückweg |
|---|---|---|
| R1 Live- und Ordertests | Baseline ist ausschließlich statische Prüfung, Build und positiv freigegebene Offline-Testliste. account_test.go, market_test.go, authentification_test.go einschließlich indirekter Initialisierung und TestMain als nicht offline behandeln. Keine pauschalen Root-Testläufe, keine Schlüsseldatei lesen, keine echten Order-/Account-Aufrufe; auch nicht mit vermeintlichem Testkonto. Keine bestehenden Tests im Planungsauftrag umschreiben. | A0 dokumentiert geprüfte Testnamen, erwartete Nebenwirkungsfreiheit und ausgeschlossene Tests; tatsächliche Ausführung nur im beauftragten Codingkontext mit blockiertem externem Netz. Ist keine sichere Offline-Auswahl belegbar: NOT_RUN für Root-Tests, Build/vet separat. Neue Modulfixtures nur lokaler Testserver oder In-Memory-Port. |
| R2 Dokumentationssubmodul | Inventar-Quellen bestehen aus eingechecktem Gitlink-Stand, versioniertem lokalem Dokumentationsmaterial und offiziellen Referenzen. A0 dokumentiert vorhandene Gitlink-ID und Quellenstand ohne Aktualisierung. A3 nutzt exakt gepinnte Dokumentationsrevision als Basis; fehlende Quelle → Inventar unvollständig, kein Generatorlauf als Ersatz und keine Schätzung angeblicher Vollständigkeit. | Quellenmaterial später mit ausdrücklich erlaubtem Zugriff bereitstellen; Abgleich gegen Gitlink und Provenienz. Ohne Quelle bleibt Vollständigkeitsgate B1/A3 blockiert; lokale Barfixture darf unabhängig entwickelt werden. |
| R3 Externer CSV-Verbraucher | Legacy ist kein Bestandteil des ersten neuen Ausgabeprofils. Kein Nachbau eines unbekannten Formats. Eigenständiges neues CSV/Parquet gemäß 04; Legacy-Adapter bleibt deaktiviert bis externer Vertrag und Referenz vorhanden sind. | E8 getrennt: E8a Root-Bestandsschutz, E8b Legacy-Verbraucher/Resume, E8c Dashboard/Leistung. E8b BLOCKED ohne Verbraucher, andere E8-Teile unabhängig. Gesamtfreigabe inklusive Legacy bleibt BLOCKED; erste vertikale Produktabnahme ohne Legacy kann im explizit abgegrenzten Scope erfolgen. |
| R4 Generator | Baseline auf unverändertem Root, make check nach Prüfung der tatsächlichen Targets; make regen/generate nicht Bestandteil des Baseline-Nachweises. Keine implizite Aktualisierung des Submoduls oder generierter Dateien. Neue Adapter nutzen vorhandene Root-Methoden oder dokumentierte Alternative aus 01. | Root-Diff leer, Baselinebefunde getrennt von Regressionen. Generatoränderungen nur gesonderter Auftrag; keine Wiederherstellung fremder Änderungen. |

A0-Ausgabe: Baseline-Commit, statisch ermittelte Modul-/Client-/Generatorgrenzen, Safe-Test-Allowlist und Ausschlussgründe, Quelleninventar, externe CSV-Nachweislücke, Dependency-Entscheidungsprotokoll nach 01, Abnahmestatus je Teil. Keine Secrets oder Schlüsseldateiinhalte. A0 gilt fachlich als abgearbeitet, wenn alle Prüfpunkte inklusive belegter Blocker erfasst sind; dies ist keine grüne Endabnahme. A1 darf unabhängig von R2/R3 fortschreiten, solange keine betroffene Fähigkeit freigegeben wird.

## 3 · Restentscheidungen aus 08

| Thema | Entscheidung jetzt | Späterer Nachweis / Blockade |
|---|---|---|
| Moduldistribution | lokaler Entwicklungsname gemäß 01; Root-Import unverändert. Kein öffentlicher Modulrelease Teil von A0–A8. | Vor gesondertem Release Distributionsort, Eigentümer, veröffentlichte Root-Version und Auflösbarkeit bestätigen. Bei Unklarheit keine Veröffentlichung; lokaler Build bleibt zulässig. |
| Betreiberidentität | getrennte OS-Sicherheitsidentitäten und Control-Kanal sind Pflicht für Löschfreigabe. Datenkanal und UI können ohne diese Trennung lesen/planen, aber nicht löschen. | A1/A7 lokale simulierte Identitäten und Negativfälle; echte Löschfähigkeit erst nach geprüftem Betreiber-Setup. Keine Abschwächung. |
| Bybit-Angebot | A3 inventarisiert dokumentiertes öffentliches Angebot, implementiert nur Spot-PT1M; B1 vervollständigt Fähigkeiten gemäß 02. Discovery-Quellen und Belegstatus bleiben explizit. | Fehlende Quellen blockieren Inventarabschluss; fehlende Livebelege blockieren Livefreigabe. Offline-Fixture nie als Livebeleg. |
| Legacy-CSV | siehe R3; externe Referenzdatei, Verbraucher-Version, Aufruf und Resume sind zwingende Eingaben des späteren Kompatibilitätstests. | Ohne diese Eingaben keine Legacy-Freigabe. |
| Dependencies | Auswahlverfahren und Rückweg aus 01 verbindlich; erste Wahl SQLite/Parquet/DuckDB und benannter Webstack. | Paket-Gate dokumentiert tatsächlich geprüfte Version, Plattform, Lizenz, Offline-Build. Keine Hostwerte oder Versionsnummern erfinden. |
| Schemas | fachliches Inventar in 03 plus nachfolgender Ergänzung; A1 erstellt mechanisch maschinenlesbare Registry, nicht neue fachliche Schnittstellen. | A1 Schema- und Generatorprüfung; A2–A6 Handler gemäß Paketvertrag, A7 vollständige Transportparität. |

## 4 · Ergänzung der fachlichen Operationsverträge

Verbindliche Nutzlasttypen: ID = nichtleerer opaker String, Version = positive Ganzzahl, Range = {start,end} UTC RFC3339, Page = {limit?,cursor?} mit Standard 25/max 100, Budget = {maxRequests,maxBytes,maxDurationMs} positive Ganzzahlen innerhalb der Obergrenzen in 03/04. Jede Auswahl bindet discoveryVersion oder snapshotId, jede Mutation idempotencyKey und soweit bestehendes Objekt geändert wird expectedVersion. Keine freien Filterobjekte: optionale Filter nur wie unten benannt. Alle Ergebnisse in gemeinsamer Envelope 03. Listen liefern items, optional nextCursor und totalEligible soweit ohne teuren Scan bestimmbar. Alle Zeitbereiche halb offen. Statuswerte exakt aus 02/03/06; keine beliebigen Strings für fachliche Enumerationen. IDs in Requests serverseitig typ- und ressourcengeprüft, keine frei wählbaren Pfade. Unbekannte Felder ablehnen.

| ID | Nutzlast (optionale Felder mit ?) | Ergebnisinhalt |
|---|---|---|
| capabilities_list | providerId?, market?, family?, Page | Inventarzeilen aus 02 mit Status, Beleg, Zugang, Einheit, disabledReason |
| instruments_list | capabilityId, discoveryVersion, search?, Page | instrumentId, symbol, listingEpoch, instrumentVersion, Status, Gültigkeit, Belege |
| fields_list | capabilityId, discoveryVersion oder snapshotId, seriesId?, Page | Feld-ID, Pfad, Typvarianten, Einheit, Masken, Schema, Auswahlstatus |
| coverage_get | seriesIds (1–20), Range, discoveryVersion, snapshotId? | je Serie Remote-/Lokalintervalle, Status, Evidenz, erwartete/beobachtete Slots und Quote oder Grund |
| catalog_list | snapshotId?, objectKind?, seriesId?, Page | Objekt-ID, Art, Version, Hash, Bytes, Schutzstatus |
| lineage_get | artifactId, direction (parents/children), Page | direkte Kanten und Objektmetadaten, keine unbegrenzte Transitivliste |
| discovery_refresh | providerId, Budget, idempotencyKey | jobId, initialer Zustand |
| availability_probe | capabilityId, instrumentId, discoveryVersion, Range, Budget, idempotencyKey | jobId; später Evidenz-ID, Bereich und Status |
| fetch_plan | seriesIds (1–20), Range, discoveryVersion, snapshotId?, mode, Budget, reason? (pflicht bei revalidate) | Planstruktur 03; live zusätzlich end oder Laufzeitgrenze |
| fetch_start | planId, planHash, idempotencyKey | jobId, Zustand, Jobversion |
| jobs_list | state?, providerId?, Page | jobId, Typ, Zustand, Fortschritt, Budget, Version |
| job_get | jobId | Jobmetadaten, Checkpoint-ID, Teilfehler, Budgetverbrauch, Ergebnisreferenzen |
| job_pause / job_resume / job_cancel | jobId, expectedVersion, idempotencyKey | jobId, neuer Zustand und Version |
| curate_preview | snapshotIds, geordnetes Kurationsrezept gemäß 04 | Planhash, betroffene Zeilen, Qualität, Kosten, Eltern |
| export_preview | snapshotIds oder resultArtifactId, Ausgabeprofil, Range? (pflicht bei Dataset), fieldIds? (pflicht bei Dataset), geordnetes Rezept gemäß 04 | Planhash, Format, Segmente, Qualitätsentscheid, Kosten |
| curate_start / export_start | planId, planHash, idempotencyKey | jobId, später Artefakt-ID/Hash |
| artifact_get | artifactId | Art, Eigentümer, Version, Hash, Bytes, Manifestreferenz, Schutz; kein Dateiinhalt |
| storage_get | objectKind?, Page | logische/physische/geteilte Bytes, Reservierungen, Speicherreserve, Backupstand |
| delete_preview | objectIds (1–100), expectedVersions | Planhash, Eltern/Kinder, Pins, blockierte Einheiten, logische/freigebbare Bytes |
| delete_confirm | planId, planHash, approvalId, idempotencyKey | jobId und Löschjournal-ID; approvalId nur aus Betreiberkanal |
| maintenance_get | capabilityId, Page | Befunde, Beleg-IDs, Prüfstand, Einschränkung |
| audit_list | actorId? (nur autorisierter Scope), operationId?, Range, Page | redigierte Ereignisse gemäß 03 |
| maintenance_report | capabilityId, evidenceIds (1–20), classification (provider/access/limit/transient/gap/parser/discovery/unknown), description, idempotencyKey | reportId/version, Status, Beleg-IDs |

Analyse-, Stichproben-, Chart-, Indikator- und Rezeptoperationen vollständig nach 03 F9/F12; keine zweite Registry. Gemeinsame fachliche Fehler aus 03; unimplementierte Operation UNAVAILABLE, unbekannte/ungültige ID INVALID_INPUT oder NOT_FOUND nach Autorisierungsprüfung, fehlendes Recht FORBIDDEN, geänderte Version STALE_PLAN/INVALID_STATE, überschrittenes Budget LIMIT/RATE_LIMITED. Kein impliziter Jobstart und keine Netzoperation aus Lesepfad. A1 erzeugt für jede ID positive/minimal gültige und negative Fixture, Schema-Hash sowie Recht aus 03; Schemaänderung mit fachlicher Bedeutungsänderung zurück zur Planentscheidung, nicht stillschweigend im Handler.

Rezeptstruktur v1: version, inputSnapshotIds, seriesIds, range, timeAxis, fieldIds (geordnet), revisionMode (snapshot/asOfStrict/asOfSimulated), calendarVersion, steps (geordnet). Erlaubte Step-Typen: project(fields), resample(raster), asOfJoin(otherSnapshotId,keys,toleranceMs), pastImpute(fieldIds,maxAgeMs), indicator(id,version,parameters), qualityGate(minCoverage?,requiredFieldIds), split(train,validation,test,horizon,embargo), scale(trainingFit,fieldIds). Je Step genau seine Parameter, keine freien Funktionen; unbekannte Kombination oder Einheitenkonflikt INVALID_INPUT/UNAVAILABLE. Export ergänzt profile (new-csv/parquet/ml-parquet/analysis-json/analysis-csv; legacy nur nach Freigabe), segmentDuration?, segmentMultiplier?, keepPartial (default true), fieldOrder. ML zusätzlich featureWindow, step, horizon, labelDefinition (registrierte versionierte ID), labelAsOf und Splitgrenzen gemäß 04. Keine aktive Labeldefinition ohne fachlich bestätigten Vertrag; generischer ML-Export ohne Label zulässig. Keine Handelsstrategie als Default.

## 5 · Abschlussbedingungen für die Übergabe

Planerisch entschieden: R1–R4, Moduldistribution, Löschgrenze, Inventar-/Live-Scope, CSV-Entkopplung, Schema- und Dependency-Gates. Unbelegte externe Tatsachen bleiben Nachweisaufgaben mit eindeutigem Blockadezustand, nicht neue freie Architekturentscheidungen. Die Entscheidung, ob ein Scope ausschließlich offline/new-profile oder zusätzlich Legacy/Live umfasst, liegt im ausdrücklichen Codingauftrag. A0–A8 dürfen bei Gesamtauftrag entlang der Abhängigkeiten umgesetzt werden; fachlich blockierte Pfade bleiben gesperrt. Kein Produktivcode, keine Ausführung, kein Testpass durch diese Ergänzung.
