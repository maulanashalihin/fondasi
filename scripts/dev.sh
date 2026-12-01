#!/bin/bash
# Dev server lifecycle manager untuk AI agent (pola dulak scripts/dev.ts).
#
#   make dev-bg      — start detached, lock file .fondasi/dev.json
#   make dev-status  — cek hidup/tidak (PID, port, URL + 3 log terakhir)
#   make dev-stop    — SIGTERM graceful, fallback SIGKILL, hapus lock
#   make dev-logs    — 50 baris terakhir (FOLLOW=1 untuk tail -f)
#   make dev-restart — stop + background
#
# Manusia: `make dev` (foreground). Lock: .fondasi/dev.json
# {pid, port, url, startedAt}. Log: .fondasi/dev.log
# Pakai binary `go build`, bukan `go run` (go run spawn child process;
# kill parent tidak membunuh child -> port nyangkut).
set -u
DIR="$(cd "$(dirname "$0")/.." && pwd)"
RUNDIR="$DIR/.fondasi"
LOCK="$RUNDIR/dev.json"
LOG="$RUNDIR/dev.log"
BIN="$RUNDIR/server.bin"
PORT="${PORT:-8080}"
DB="${DB_PATH:-$DIR/data/app.db}"
BASE="http://localhost:$PORT"

mkdir -p "$RUNDIR"
alive() { kill -0 "$1" 2>/dev/null; }
port_busy() { curl -sf -o /dev/null --max-time 2 "$BASE/healthz" 2>/dev/null; }

read_lock() { [ -f "$LOCK" ] && cat "$LOCK" || echo ""; }
lock_pid() { grep -o '"pid":[0-9]*' "$LOCK" 2>/dev/null | grep -o '[0-9]*'; }

managed_up() { [ -f "$LOCK" ] && alive "$(lock_pid)" && port_busy; }

cmd_background() {
  if [ -f "$LOCK" ] && alive "$(lock_pid)"; then
    echo "Server already running at $BASE (pid $(lock_pid))"
    echo "Run \`make dev-stop\` to stop it first."
    return 0
  fi
  rm -f "$LOCK"
  if port_busy; then
    echo "Port $PORT sudah dipakai (server MANUAL manusia / proses lain)."
    echo "Jangan start dua-duanya — pakai yang sudah nyala, atau matikan dulu."
    exit 1
  fi
  (cd "$DIR" && go run github.com/a-h/templ/cmd/templ@latest generate >/dev/null 2>&1)
  (cd "$DIR" && go build -o "$BIN" ./cmd/server) || exit 1
  : > "$LOG"
  (cd "$DIR" && PORT="$PORT" DB_PATH="$DB" BASE_URL="$BASE" APP_ENV=dev EMAIL_DRIVER=log nohup "$BIN" </dev/null >>"$LOG" 2>&1 & echo $! > "$LOCK.pid")
  pid="$(cat "$LOCK.pid")"; rm -f "$LOCK.pid"
  for _ in $(seq 1 60); do
    sleep 0.5
    alive "$pid" || { echo "Server exited. Logs:"; tail -20 "$LOG"; exit 1; }
    if grep -q "fondasi listening" "$LOG" 2>/dev/null && port_busy; then
      printf '{"pid":%s,"port":%s,"url":"%s","startedAt":"%s"}\n' "$pid" "$PORT" "$BASE" "$(date -u +%FT%TZ)" > "$LOCK"
      echo "Server ready at $BASE (pid $pid)"
      echo "Logs:  make dev-logs"
      echo "Stop:  make dev-stop"
      return 0
    fi
  done
  echo "Server tidak ready dalam 30s. Logs:"; tail -20 "$LOG"; exit 1
}

cmd_status() {
  if [ ! -f "$LOCK" ]; then echo "No dev server running."; return 0; fi
  if ! alive "$(lock_pid)"; then echo "Dev server is not running (stale lock removed)."; rm -f "$LOCK"; return 0; fi
  echo "Running: $BASE (pid $(lock_pid))"
  tail -3 "$LOG" 2>/dev/null | sed 's/^/  /'
}

cmd_stop() {
  if [ ! -f "$LOCK" ]; then echo "No dev server running."; return 0; fi
  pid="$(lock_pid)"
  if ! alive "$pid"; then echo "Dev server was not running (stale lock removed)."; rm -f "$LOCK"; return 0; fi
  kill "$pid" 2>/dev/null
  for _ in $(seq 1 50); do alive "$pid" || break; sleep 0.1; done
  if alive "$pid"; then echo "Sending SIGKILL..."; kill -9 "$pid" 2>/dev/null; fi
  rm -f "$LOCK"
  echo "Dev server stopped."
}

cmd_logs() {
  [ -f "$LOG" ] || { echo "No log file found. Is the server running?"; return 0; }
  if [ "${FOLLOW:-0}" = "1" ]; then tail -f "$LOG"; else tail -50 "$LOG"; fi
}

case "${1:-help}" in
  background) cmd_background;;
  status) cmd_status;;
  stop) cmd_stop;;
  logs) cmd_logs;;
  restart) "$0" stop; "$0" background;;
  *) echo "Usage: $0 {background|status|stop|logs|restart}"; exit 1;;
esac
