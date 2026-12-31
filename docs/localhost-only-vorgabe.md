# Verbindliche Betriebsvorgabe · Localhost-only, kein externer Zugriff

Datum: 2026-12-30 · Auslöser: Sebastian („Wenn ich hier unser Go-Zeug im Browser laufen haben will, dann möchte ich das auf Localhost und zwar so, dass da niemand rankommt.") · Status: **festgeschrieben, im Code bereits durchgesetzt**

## Vorgabe

Der Go-Marktdaten-Dienst (und jeder künftige lokale Zugang desselben Dienstes, einschließlich Dashboard und eines späteren MCP-Servers) wird **ausschließlich auf Localhost** betrieben: numerische Loopback-Adressen (`127.0.0.0/8`, `[::1]`), niemals `0.0.0.0`, `[::]`, LAN-, Public- oder DNS-Hostnamen. **Es gibt keine Veröffentlichung nach außen** — kein Port-Forwarding, kein Tunnel, kein Reverse-Proxy, kein Cloud-Deploy, keine Freigabe im LAN, kein exponierter MCP-Endpunkt. Wenn das Go-Zeug im Browser läuft, geschieht das lokal auf derselben Maschine und für niemanden sonst.

## Ist-Beleg（Umsetzung und Tests)

| Ebene | Beleg | Verhalten |
|---|---|---|
| Server-Start | `marketdata/cmd/marketdata/main.go:40–61` `validateLoopbackAddr` | akzeptiert nur `net.ParseIP(host).IsLoopback()` mit gültigem Port; Default `127.0.0.1:8787`; **fail-closed beim Start**, nicht erst pro Request |
| WHY im Code | Kommentar `main.go:40–44` | Hostname löst über DNS/hosts umgeleitet werden; Wildcard/externe IP würde das unauthentifizierte lokale Akteur-Modell über diesen Host hinaus exponieren |
| Regressionstest | `marketdata/cmd/marketdata/main_test.go:7–26` `TestValidateLoopbackAddr` | `127.0.0.1`, `127.0.0.2`, `[::1]` gültig; `""`, `:8787`, `0.0.0.0`, `[::]`, `localhost`, `example.com`, `192.168.*`, `10.*`, Port 0/65536/http **müssen abgelehnt werden** |
| CSRF | `main.go:63–77` `resolveCSRFToken` + Test `TestResolveCSRFTokenRandomPerRun` | zufälliges 32-Byte-Token pro Lauf (kein vorhersehbarer Default), nur in der lokalen Dashboard-Seite ausgeliefert, nie geloggt |
| Launcher | `marketdata/start-dashboard.sh`, `marketdata/bybit-go5-dashboard.desktop` | `URL="http://127.0.0.1:8787/ui/"`, `HEALTH="http://127.0.0.1:8787/healthz"` |
| Laufender Prozess (30.12., 15:xx) | `ss -ltnp` | `127.0.0.1:8787` an `bybit-go5-marketdata` (PID 6075) — kein externer Listener |
| Browser-Live-Test (30.12.) | `docs/steuerung/2026-12-30-dashboard-live-ergebnisse.md` | `127.0.0.1:18787`, lokaler Fixture-Proxy `127.0.0.1:19999`, eigene CA, kein externer Providerverkehr |

## Grenzen und Konsequenzen

- **Kein „nach außen stellen":** Auch wenn Sebastian im selben Satz von „stellen … eigentlich" sprach, ist die verbindliche Zielvorgabe eindeutig Localhost ohne Fremdzugriff; eine externe Bereitstellung ist damit **nicht** beauftragt und widerspricht dieser Festschreibung. Sollte später bewusst ein remotely erreichbarer Betrieb gewollt sein, braucht es ein ausdrückliches neues GO plus eigenes Authentifizierungs-/Autorisierungs-, TLS- und Audit-Konzept — die heutige Akteur- und CSRF-Modellierung reicht dafür nicht.
- **Für den künftigen MCP-Server (von Sebastian gebaut):** stdio oder ausschließlich lokaler Loopback; kein exponierter Socket/Endpunkt, keine Veröffentlichung ins Netz; dieselbe `CallChecked`- und Rechtegrenze wie das Dashboard.
- **Verifikation bei Änderung:** Jede Änderung an Bindung, Launcher, Proxy oder Transport muss `TestValidateLoopbackAddr` grün halten und einen sichtbaren Start-Abbruch bei externer Adresse belegen. Kein `>/dev/null`-Schlucken, keine Umgehung über Umgebungsvariablen oder Tunnel.
