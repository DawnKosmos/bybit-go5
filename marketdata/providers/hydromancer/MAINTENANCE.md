# Hydromancer-Adapter · Wartungsstand

Stand: 30. Dezember 2026 · Provider-Adapter-Plan P5 · **blocked** (kein aktiver Client)

## Dokumentierter Stand

Quelle: `docs/round-one/round-one-provider-map.md` (25.12.2026),
`https://hydromancer.xyz/hyperliquid-historical-data`:
1-Sekunden-OHLCV für Hyperliquid, partitioniertes Parquet, Fills und
Orderbuch-Snapshots.

## Konkret fehlende Vertragsinformationen (deshalb `blocked`)

- Endpunkt- bzw. Objektpfad und Host für Daten-/Parquet-Abrufe
- Authentifizierungsverfahren und exakter Env-Name
  (`HYDROMANCER_API_KEY` ist ein Platzhalter, kein belegter Name)
- Parquet-Spalten-/Zeittyp-Schema, Symbol-/Marktkodierung,
  Partitionsaufbau und Zeitzonensemantik
- Abdeckung je Markt und historischer Horizont
- Rate Limits, Nutzungsbedingungen, Kosten und Abrechnungsmodell

## Status-Trennung

| Ebene | Wert |
|---|---|
| Implementierung | `blocked` (passives Inventar, kein Client, kein erfundenes Schema) |
| Zugang | `blocked` mit konkretem Grund, unabhängig von Env-Variablen |
| Pipeline | `false` (kein `PT1S`/Parquet-Format im Kern, Plan §9) |
| Live-Nachweis | `NOT_RUN` |

## Nächster Schritt (§8)

Primärdoku und Zugangs-/Kostenmodell verifizieren; erst danach
Offline-Fixtures, Parser und ein aktiver Client mit Zugangs-Gate
umsetzen. Bis dahin bleibt der sichtbare `blocked`-Eintrag im Dashboard.
