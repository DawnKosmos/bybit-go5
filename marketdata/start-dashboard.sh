#!/usr/bin/env bash
# Startet den lokalen bybit-go5-Marktdaten-Server (Dashboard) und oeffnet
# ihn im Browser. Doppelklick aus dem Dateimanager (via
# bybit-go5-dashboard.desktop) oder Start aus dem Omarchy-App-Menue.
#
# Aufruf:
#   ./start-dashboard.sh           Server starten (falls noetig) + Browser oeffnen
#   ./start-dashboard.sh stop      nur den von diesem Script gestarteten Server stoppen
#   ./start-dashboard.sh --help    diese Hilfe, startet nichts
# Env: NO_BROWSER=1 unterdrueckt das Browser-Oeffnen.
set -euo pipefail

# WHY: .desktop-Launcher starten mit beliebigem Arbeitsverzeichnis (meist
# $HOME) - alle Pfade muessen absolut aus der Script-Position abgeleitet
# werden, nie relativ zum Aufruf-CWD.
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
MODULE_DIR="$SCRIPT_DIR"
BIN="$HOME/.local/bin/bybit-go5-marketdata"
STATE_DIR="$HOME/.local/state/bybit-go5-marketdata"
LOG="$STATE_DIR/server.log"
PIDFILE="$STATE_DIR/server.pid"
URL="http://127.0.0.1:8787/ui/"
HEALTH="http://127.0.0.1:8787/healthz"

notify() { # WHY: Terminal=false-Launcher versteckt Fehler - zusaetzlich Desktop-Notification
  command -v notify-send >/dev/null 2>&1 && notify-send "Bybit-Go5 Dashboard" "$1" || true
}

die() {
  echo "FEHLER: $*" >&2
  notify "$* (Details: $LOG)"
  exit 1
}

start_pid() { # PID aus Pidfile oder leer; WHY Pidfile statt pkill: fremde/Instanzen nie aus Versehen killen
  [ -f "$PIDFILE" ] && cat "$PIDFILE" || true
}

stop_server() {
  local pid
  pid="$(start_pid)"
  if [ -z "$pid" ] || ! kill -0 "$pid" 2>/dev/null; then
    echo "Kein per Script gestarteter Server gefunden (Pidfile leer/veraltet)."
    echo "Ein anders gestarteter Server auf Port 8787 bleibt unberuehrt."
    return 0
  fi
  kill "$pid"
  echo "Server (PID $pid) gestoppt."
  rm -f "$PIDFILE"
}

already_running() {
  curl -fsS --max-time 2 "$HEALTH" >/dev/null 2>&1
}

open_browser() {
  [ "${NO_BROWSER:-}" = "1" ] && return 0
  # WHY kein >/dev/null-Schlucken des Ergebnisses: Misslingen sichtbar machen,
  # URL aber immer als Fallback ausgeben.
  xdg-open "$URL" >/dev/null 2>&1 || echo "Browser konnte nicht geoeffnet werden - bitte manuell aufrufen: $URL"
}

case "${1:-}" in
  --help|-h)
    echo "Usage: start-dashboard.sh [stop|--help]"
    echo "Startet den bybit-go5-Marktdaten-Server auf 127.0.0.1:8787 (idempotent)"
    echo "und oeffnet $URL im Browser. Log: $LOG"
    exit 0
    ;;
  stop)
    stop_server
    exit 0
    ;;
  "") ;;
  *) die "Unbekanntes Argument: $1 (siehe --help)" ;;
esac

# WHY Idempotenz vor allem: Laeuft schon ein Server (z. B. per Deployment
# gestartet), niemals einen zweiten starten - nur Browser oeffnen.
if already_running; then
  echo "Server laeuft bereits auf 127.0.0.1:8787 - oeffne Dashboard, kein Neustart."
  open_browser
  exit 0
fi

# WHY Go noetig: Das Binary wird bei jedem Start frisch gebaut (kein
# veraltetes Binary), der Go-Cache macht das schnell; fehlt Go, fail-closed.
command -v go >/dev/null 2>&1 || die "go nicht im PATH gefunden - Server kann nicht gebaut werden."
mkdir -p "$(dirname "$BIN")" "$STATE_DIR"

# WHY temporaeres Binary + mv: Atomares Ersetzen verhindert halb geschriebene
# oder gerade ausgefuehrte Binaries.
TMP_BIN="$BIN.tmp.$$"
trap 'rm -f "$TMP_BIN"' EXIT
(cd "$MODULE_DIR" && go build -o "$TMP_BIN" ./cmd/marketdata) \
  || die "go build fehlgeschlagen (siehe Ausgabe oben)."
mv "$TMP_BIN" "$BIN"
trap - EXIT

# WHY setsid+nohup: Genau das war der Ausfall - ein im Terminal gestarteter
# Server stirbt mit der Session. Abgekoppelt ueberlebt er sie.
setsid nohup "$BIN" >>"$LOG" 2>&1 &
echo $! >"$PIDFILE"

# WHY Warten auf /healthz statt fixer sleep-Zahl: Fertig-Meldung kommt vom
# Server selbst; bei Fehlstart Log-Schwanz sichtbar zeigen statt still zu scheitern.
for _ in $(seq 1 40); do
  if already_running; then
    echo "Server gestartet (PID $(cat "$PIDFILE")), Dashboard: $URL"
    open_browser
    exit 0
  fi
  sleep 0.5
done

echo "FEHLER: Server antwortet nicht auf $HEALTH. Letzte Log-Zeilen:" >&2
tail -n 20 "$LOG" >&2 || true
notify "Serverstart fehlgeschlagen - Details: $LOG"
exit 1
