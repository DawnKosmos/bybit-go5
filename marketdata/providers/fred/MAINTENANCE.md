# FRED-Adapter · Wartung und Vertragsstand

Stand: 30. Dezember 2026 · Provider-Adapter-Plan P4 · `liveStatus: NOT_RUN`

## Belegter Vertrag

- Quelle: `docs/round-one/round-one-provider-map.md` (25.12.2026) mit Primärquellen
  `https://fred.stlouisfed.org/docs/api/fred/series_search.html` und
  `https://fred.stlouisfed.org/docs/api/api_key.html`.
- Zugang: Registrierung + API-Key, ausschließlich aus `FRED_API_KEY`
  (Env-Name, kein Wert in Code/Konfiguration/Captures).
- Basis-URL: `https://api.stlouisfed.org/fred`; `file_type=json`;
  `api_key` als Query-Parameter ⇒ Redaction in jeder Fehlermeldung,
  jedem Header und jedem Capture-Body (`redact.go`).
- Capabilities: `fred.series.search`, `fred.series.metadata`,
  `fred.series.observations` (Familie `macro`, `pipelineEnabled: false`).
- Zeit- und Vintage-Semantik: `realtime_start`/`realtime_end` als
  Veröffentlichungsfenster an FRED; lokale Datumsfilter `[start,end)`
  (halboffen); `value="."` ist fehlend (`present=false`), nicht `0`.
  Alle Werte bleiben exakte Dezimalstrings, Sortierung stabil nach
  `(realtime_start, realtime_end, date)`.

## Getrennte Statusfelder

| Ebene | Wert | Grund |
|---|---|---|
| Implementierung | `implemented` | Offline-Adapter, Fixtures und Vertragstests vorhanden |
| Laufzeitzugang | `access_required` / `ready` | aus `FRED_API_KEY` berechnet; ohne Key **kein** Netzaufruf |
| Pipeline | `false` | Makro-Reihen sind keine OHLCV-Bars (Plan §7.4) |
| Live-Nachweis | `NOT_RUN` | keine belegte Live-Probe; kein `PASS` ohne Probe |

## Nicht in dieser Sitzung verifiziert (keine Erfindung)

Die Primärdokumentation von `/series`, `/series/observations`, exakte
Feldnamen jenseits der Fixtures, Rate-Limit-Werte und Antwortgrenzen
konnte nicht erneut gegen die Live-Doku geprüft werden (Web-Recherche
blockiert). Deshalb sind keine konkreten Limits oder Vollständigkeit
behauptet; die Antwortfelder sind als `documented` geführt und werden
mit Offline-Fixtures getestet. Live-Probe erst nach `FRED_API_KEY` und
§8-Schritt 1 (`FRED_LIVE=1`).
