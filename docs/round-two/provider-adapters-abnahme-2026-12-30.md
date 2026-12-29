# Abschlussbericht: Provider-Adapter + Binance.US (30. Dezember 2026)

Branch: `dev/provider-adapters` (seriell von `dev/data-monster` @ `ebca5eb`).
Scope: Provider-Adapter-Plan P0–P7 plus Binance.US auf Sebastianes Auftrag.
Kein Push, kein Merge, kein PR; alle Commits lokal.

## Geliefert

| Phase | Commit | Inhalt |
|---|---|---|
| P0/P1 | `04f9140` | `app.ProviderRegistry`, Deskriptoren/Inventar, `capabilities_list` (HTTP/MCP-Parität), Access-Gate, Env-/Secret-Redaction, additive DB-Migration, Plan-/Job-/Worker-Bindung |
| P2 | `9980454` | Dashboard dynamisch aus `capabilities_list`, kein `bybit`-Literal, `disabledReason`, `dist` neu gebaut |
| P3 | `6a89855` | Binance-E2E offline (Discovery→Plan→Job→Worker→Coverage, 2 Minuten, 0 Bybit-Aufrufe) |
| P4 | `a24f504` | `providers/fred`: `/series/search`, `/series`, `/series/observations` (Vintages, `[start,end)`, `"."`=fehlend, exakte Dezimalstrings), `FRED_API_KEY`-Gate ohne Netz, `api_key`-Redaction, 3 Deskriptoren, `MAINTENANCE.md` |
| Extra | `600f0df` | Binance.US als zweite Registry-Instanz desselben parametrisierten Adapters (`binance.us`, `binance.us.spot.bars.pt1m`, `instr_binance_us_*`, `api.binance.us`), Registry-gesteuerte Capability-Bindung statt ID-Switch, isolierte E2E mit 0 Aufrufen an `binance.com`/`bybit` |
| P5 | `14da038` | `providers/hydromancer`: sichtbarer `blocked`-Eintrag (3 Capabilities), kein aktiver Client, konkret fehlender Vertrag, `MAINTENANCE.md` |
| P6 | `5511330` | `providers/dukascopy`: sichtbarer `blocked`-Eintrag (`dukascopy.fx.ticks`), kein S3-Client, keine kostenpflichtige Anfrage, keine spekulative LZMA-Abhängigkeit, `MAINTENANCE.md` |
| P7 | dieser Stand | Doku, Volltests, Build, §8-Liste |

## Warum Binance.US parametrisiert statt Copy-Paste

- **Kein Duplikat:** ein `binance.Adapter` mit `BaseURL` + `ProviderID`
  bedient beide Entitäten; Client, Capture, Parser und Fixtures bleiben
  eine einzige Wartungsstelle.
- **Kein Cross-Import:** kein Provider-Paket importiert ein anderes
  (Plan §6 / 01-B2); Binance.US liegt im selben Paket als eigene
  Registry-Instanz, nicht als `providers/binanceus`-Kopie.
- **Saubere Isolation:** eigene Provider-ID, eigene Capability-IDs,
  eigene Instrument-IDs, eigener Fetcher/Discovery-Eintrag; identische
  Symbole bleiben getrennt. Kein Erbe von B2-`liveStatus=PASS`.
- **Dashboard automatisch:** die Auswahl liest `capabilities_list`;
  `binance.us` erscheint ohne Frontend-Sonderfall.

## Verifikation (offline, deterministisch)

- `go test ./... -count=1`: alle Pakete grün (inkl. `acceptance`,
  `app`, `providers/{binance,bybit,fred,hydromancer,dukascopy}`,
  `cmd/marketdata`, `transport`, `storage`).
- Neue Regressionstests: FRED Access-Gate (0 Net.aufrufe), Fixtures/
  Vintages/Presence, 401/403/429/5xx/Malformed + Key-Redaction,
  Registry-Deskriptoren; Binance.US E2E-Isolation (0 `binance.com`,
  0 `bybit`); `cmd/marketdata` Registry-/Worker-Bindung und
  `MARKETDATA_PROVIDERS`-Filter; Frontend-Inventar-Test für alle
  sechs Provider + `blocked`-Gründe.
- `npm test`: 33/33 grün; `npm run build`: grün; eingebettetes `dist`
  anschließend per `go test ./...` geprüft.
- Alle berührten Go-/TS-Dateien ≤300 Zeilen; `git status --porcelain`
  leer nach Abschluss-Commit.

## Separat ausgewiesene Blocker und offene Live-Proben (§8)

1. **FRED:** `FRED_API_KEY` beschaffen, dann `FRED_LIVE=1`-Probe
   (Search, Metadata, Observations/Vintages); exakte Schema-/Limit-
   Prüfung gegen Primärdoku nach Wiederherstellung der Web-Recherche.
2. **Hydromancer:** Primärdoku für Pfad/Format, Auth, Abdeckung und
   Kosten verifizieren; erst danach aktiven Client bauen.
3. **Dukascopy:** AWS-Requester-Pays-Zugang, Kostenbudget/Freigabe,
   Pfad-/bi5-Format verifizieren; Formatgabe entscheidet über
   Dependencies (§7.6).
4. **Binance.US:** Endpunktumfang/Parität, regionale Verfügbarkeit und
   Nutzungsbedingungen aus Primärquellen prüfen; erst dann Live-Probe
   und ggf. `liveStatus`.
5. **Region/Netz (belegter Befund):** `api.bybit.com` aus aktuellem
   US-Exit (`ipinfo.io/country=US`) → HTTP 403, Body
   `{ error:The Amazon CloudFront distribution is configured to block access from your country }`.
   Ursache ist der CloudFront-Geo-Block für die gesperrte Jurisdiktion
   USA, nicht Key oder Code. Eine verifizierte Positivliste der
   erlaubten Länder liegt nicht vor (Web-Recherche blockiert); kein
   Rat zur Umgehung regionaler Sperren per VPN.
6. **Optionale Folgeentscheidung:** Pipeline-Anbindung von
   Trades/Book/Ticks/Makro (derzeit Adapter-only; §7.4).

## Laufzeit-Hinweis

Die installierte lokale Dienst-Binary
`/home/antonm/.local/bin/bybit-go5-marketdata` (PID 25725,
`127.0.0.1:8787`) wurde in diesem Ablauf nicht ersetzt; das Dashboard
zeigt dort bis zu einem lokalen Neubau/Neustart ggf. noch die alte
Decode-Fehlermeldung. Neue Binaries/Tests laufen über den Branch.
