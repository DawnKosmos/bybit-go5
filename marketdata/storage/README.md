# storage · SQLite-Katalog, Rohobjekte, Journal (A2)

## Dependency-Gate: SQLite-Treiber (01 F13, gemessen 2026-12-25)

| Feld | Entscheidung / Messwert |
|---|---|
| Treiber | `modernc.org/sqlite v1.64.0` (rein Go, **kein cgo**) |
| Nachweis | Minimaler reproduzierbarer Build im Scratch-Modul: `CREATE/INSERT/SELECT` auf `:memory:` → OK (`go1.27.5 linux/amd64`); danach Offline-Build aus dem Modulcache (`GOPROXY=off`) grün |
| Transitiv | 26 Module gesamt (u. a. `modernc.org/libc v1.80.1`, `mathutil v1.7.1`, `memory v1.12.1`, `google/uuid v1.6.0`) — alle im Cache gepinnt, `go.sum` verbindlich |
| Lizenz | BSD-artige Bedingungen (SQLite-Autoren-Lizenz in der `LICENSE`-Datei des Moduls gelesen); keine inkompatible Copyleft-Bedinung |
| Warum nicht `mattn/go-sqlite3` | cgo/nativer Build je Zielplattform; 01 verlangt Prüfung nativer Abhängigkeiten und benennt Arrow-Go als Rückweg, falls native Abhängigkeit untragbar ist. Reines Go bleibt offline- und cross-compile-fähig. |
| Rückweg | Letzte funktionierende Version + kompatibles Speicherformat (SQLite-Datei/WAL ist das Format); bei Formatwechsel Migration mit Backup (`02` Schritt 4). |

**WHY go-Direktive 1.26 im Modul:** Der Treiber hebt die Modul-`go`-Direktive an (`go get` hat `go 1.21` → `1.26.0` angehoben). Root-Modul (`go 1.19`) bleibt unberührt.

## Dependency-Gate: Parquet-Writer (A3, gemessen 2026-12-25)

| Feld | Entscheidung / Messwert |
|---|---|
| Writer | `github.com/parquet-go/parquet-go v0.34.1` (rein Go) |
| Nachweis | Minimaler Build: Schreiben + Lesen von 2 Zeilen, `PAR1`-Magic, Roundtrip exakt; Offline-Build aus Cache grün |
| Lizenz | Apache-2.0 (LICENSE-Datei im Modul gelesen); 20 transitive Module im Gate-Modul |
| Schema | `DECIMAL(38,18)` über `[16]byte`; Skala-/Präzisionsüberlauf = Fehler (Mapping gesperrt), nie Rundung (`parquet.go`, `TestDecimal128OverflowLockedNotRounded`) |
| Rückweg | Letzte funktionierende Version; Format ist Parquet-Standarddatei, lesbar ohne diesen Writer |

## Vertrag (02 F6)

- Zustandsautomat `RESERVED → RECEIVING → SEALED → RAW_COMMITTED → STAGED
  → PUBLISHED`, dazu `QUARANTINED` (Parser-/Fragmentfehler) und
  `TOMBSTONED → PURGED` (Löschpfad, A7). Illegale Übergänge sind Fehler.
- Lease 60 s, Heartbeat 15 s, monotone Fencing-Epoch je Attempt; stale
  Writer und abgelaufene Leases werden an jeder Schreibgrenze abgelehnt.
- Publish: alle Einträge werden **vor** der Transaktion verifiziert;
  Manifest, Kanten, Checkpoint und Attempt-Zustand committen in **einer**
  SQLite-Transaktion. Kein Leser sieht eine halbe Veröffentlichung.
- Recovery vor jedem neuen Abruf: Fragmente vor Seal werden quarantänisiert
  (nie Vollständigkeit unterstellt), versiegelte Temp-Dateien bleiben
  wiederverarbeitbar, CAS-Datei-ohne-Katalogeintrag wird idempotent geheilt,
  verwaiste Temp-Dateien werden isoliert, fehlende Objekte werden als
  Sperre gemeldet statt als Erfolg.
- Backup pinnt die referenzierte Hashliste, kopiert DB (`VACUUM INTO`) und
  Objekte; Restore nur in leeres Ziel mit Hash-Verifikation je Objekt.
