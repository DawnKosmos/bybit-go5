# marketdata · lokaler Marktdaten-Dienst (in Aufbau)

Optionales Go-Modul neben der bestehenden Bibliothek (`01-architektur.md`).
Der Root-Import `github.com/DawnKosmos/bybit-go5` bleibt unverändert; dieses
Modul ist `github.com/DawnKosmos/bybit-go5/marketdata` mit lokaler
`replace`-Bindung an den Root-Checkout (kein Release in A0–A8, `09` §3).

## A1-Stand

- `domain/` — IDs, UTC-Zeit/Intervalle, exakte Dezimalwerte, Bar-Vertrag,
  Fehlerkodes mit HTTP-Zuordnung (nur Standardbibliothek).
- `app/` — Operationsregister (Schemas aus `03` + `09` §4), Envelope,
  Akteurs-/Rechtemodell (standardmäßig leer), Fixture-Uhr, Dispatch-Gate:
  Lookup → Schema → Authentifizierung → Recht → Handler. Nicht
  implementierte Operationen antworten `UNAVAILABLE` ohne Nebenwirkung.
- `transport/` — minimale HTTP-Harness (`POST /api/v1/{operation}`) und
  MCP-Brücken-Harness über denselben Dispatch; echte Socket-/Session-
  Härtung folgt in A7.

Alle Tests sind offline (kein Providerkontakt, keine Schlüssel).
Root-Tests bleiben ausgeschlossen (`docs/round-two/A0-baseline.md` §3).
