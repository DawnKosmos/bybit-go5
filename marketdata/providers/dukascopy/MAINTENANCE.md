# Dukascopy-Adapter · Wartungsstand

Stand: 30. Dezember 2026 · Provider-Adapter-Plan P6 · **blocked** (kein aktiver Client)

## Dokumentierter Stand

Quelle: `docs/round-one/round-one-provider-map.md` (25.12.2026),
`https://www.dukascopy.com/swiss/english/marketwatch/historical/`:
historische Tickdateien über S3 Requester Pays; **nicht kostenfrei**.
Dukascopy darf nicht pauschal als kostenfrei bezeichnet werden.

## Konkret fehlende Vertragsinformationen (deshalb `blocked`)

- S3-Bucket, Region und Objektpfad-/Partitionsschema
- Kompressions-/Dateiformat (bi5; LZMA-/xz-Entscheidung §7.6 bleibt
  vertagt, bis das Format primär bestätigt ist — keine neue Dependency)
- Symbolnamen-, Zeitzonen- und Tick-Feldsemantik
- Exakter AWS-Credential-/Requester-Pays-Mechanismus
- Kostenbudget und gesondertes Kosten-Opt-in (§4.5: `*_LIVE=1`
  allein genügt nicht; bevorzugt AWS-Zugang und begrenztes Budget)

## Status-Trennung

| Ebene | Wert |
|---|---|
| Implementierung | `blocked` (passives Inventar, kein S3-/HTTP-Client) |
| Zugang/Kosten | `blocked` mit konkretem Grund; keine kostenpflichtige Anfrage |
| Pipeline | `false` (kein Tick-Format im Kern, Plan §9) |
| Live-Nachweis | `NOT_RUN` |

## Nächster Schritt (§8)

AWS-Zugang und Requester-Pays-Kostenfreigabe/Budget klären, Format und
Pfad primär verifizieren; erst danach Offline-Fixtures, Parser und
Gated Client umsetzen. Bis dahin bleibt der sichtbare `blocked`-Eintrag
im Dashboard.
