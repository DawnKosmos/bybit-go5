# A7 · Transport-/Registry-Härtung, Audit, Löschjournal

Stand: `marketdata/`-Modul, `dev/data-monster`. Alle 37 Operationen aus
03+09 sind implementiert (A0-Notiz „38“ war ein Zählfehler; die 03-Tabelle
plus 09-Rezeptoperationen ergeben 37). Offline-Nachweis je 06-Matrix:
jede Operation über HTTP und MCP mit identischer Berechtigung und
identischem fachlichem Fehler, Security- und Lösch-/Wiederanlaufmatrix.

## Geliefert

- **Registry-Vollständigkeit**: `coverage_get` (lokale finale Intervalle
  + Lücken, remote `NOT_RUN` ohne Online-Probe), `maintenance_get`,
  `maintenance_report` (idempotent, klassifiziert), `audit_list`
  (gefiltert, gebundener Cursor), `delete_preview`, `delete_confirm`.
- **Audit**: Append-only je Dispatch (auch abgelehnte Versuche), über
  einen Wrapper um `Dispatch` — kein Handler kann ihn umgehen. Nur
  Zeitstempel, Request-ID, Akteur, Operation, Recht, Ergebnis/Code;
  **keine Parameter, Geheimnisse oder Rohidentitäten** (07/E7).
- **Löschvertrag (02/03/09 R3)**: Vorschau ermittelt transitive Kinder,
  aktive Snapshot-Pins (über Manifestkanten aufgelöst), blockierte
  Einheiten, logische/freigebbare Bytes und bindet den Plan an Akteur,
  Hash und 5-Minuten-TTL. `delete_confirm` verlangt zusätzlich eine
  einmalige, atomar konsumierte Betreiberfreigabe aus getrenntem
  Kanal (`OperatorCheck` + 5-min-TTL); ohne diese Trennung bleibt die
  Operation `UNAVAILABLE`. Danach Tombstone + Löschjournal vor
  Physik-Entfernung; Entfernung verweigert bei Manifestreferenz.
- **Transporthärtung**: HTTP Host-/Origin-Exact-Allowlist (kein CORS),
  CSRF-Token in konstanter Zeit, Security-Header, Antwortgrenze 1 MiB;
  MCP Antwortgrenze 64 KiB — Überschreitung `LIMIT` mit engerem
  Vorschlag statt abgeschnittenem JSON. Actor ausschließlich aus
  authentifiziertem Resolver, niemals aus Request-JSON.
- **E7 CAS-Integrität (Lücke behoben)**: Manifestlesungen prüfen
  Existenz und SHA-256 jedes Eintrags (`readVerified`); fehlende oder
  beschädigte Objekte sperren die Lesung statt still überdeckt zu
  werden. Keine falsche Abdeckung nach Löschung, Journal/Tombstones
  überstehen Neustart.

## Ehrliche Grenzen

- Reale Betreiber-OS-Identitäten/Control-Kanal sind nicht eingerichtet;
  `delete_confirm` ist mit simuliertem getrenntem Operator im Test
  nachgewiesen, produktiv weiterhin gesperrt (09 R3).
- Live-Provider, Legacy-CSV und Terminal-/Nightrun-Abnahme bleiben
  separat (NOT_RUN/BLOCKED).

## Nachweis

`go test ./...`, `go vet ./...`, `-race` app/storage/bybit/transport
grün. Neue Tests: `app/a7_test.go`, `transport/a7_test.go` (Parität
aller 37 Operationen, Security, Grenzen), `storage/delete_restart_test.go`.
Root-Modul unverändert; `make check` Baseline-Fehler bleibt
vorbestehend (`account_test.go:15`).
