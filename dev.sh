#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"
export PATH="/usr/local/go/bin:$HOME/go/bin:$PATH"

APP_PORT=3000
VITE_PORT=3200
SSR_PORT=13714
LOG_DIR=storage/logs
mkdir -p "$LOG_DIR"

command -v go >/dev/null || { echo "go not found"; exit 1; }
command -v node >/dev/null || { echo "node not found"; exit 1; }
command -v npm >/dev/null || { echo "npm not found"; exit 1; }

[ -f .env ] || cp .env.example .env
[ -d node_modules ] || npm install
go mod download

free_port() {
  local pids
  pids=$(ss -ltnp 2>/dev/null | awk -v p=":$1\$" '$4 ~ p {print $NF}' | grep -o 'pid=[0-9]*' | cut -d= -f2 | sort -u || true)
  if [ -z "$pids" ]; then
    return 0
  fi
  echo "Killing stale process on :$1 ($pids)"
  kill $pids 2>/dev/null || true
  sleep 1
  kill -9 $pids 2>/dev/null || true
}

free_port $APP_PORT
free_port $VITE_PORT
free_port $SSR_PORT
pkill -x air 2>/dev/null || true
rm -f public/hot

pids=()
stopping=0
cleanup() {
  [ "$stopping" -eq 1 ] && return
  stopping=1
  echo
  echo "Stopping dev servers..."
  for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
  for p in $APP_PORT $VITE_PORT $SSR_PORT; do free_port $p; done
  wait 2>/dev/null || true
}
trap cleanup EXIT INT TERM HUP

app_server() {
  if command -v air >/dev/null; then
    air
  else
    go run .
  fi
}

npm run dev >"$LOG_DIR/vite.log" 2>&1 &
pids+=($!)
echo "Vite        : http://localhost:$VITE_PORT (log $LOG_DIR/vite.log)"

for _ in $(seq 1 60); do [ -f public/hot ] && break; sleep 0.5; done
if [ ! -f public/hot ]; then
  echo "Vite failed to start, see $LOG_DIR/vite.log"
  exit 1
fi

app_server >"$LOG_DIR/app.log" 2>&1 &
pids+=($!)
echo "App         : http://localhost:$APP_PORT (log $LOG_DIR/app.log)"

if [ -f resources/bootstrap/assets/ssr.js ] && [ -d public/build ]; then
  node resources/bootstrap/assets/ssr.js >"$LOG_DIR/ssr.log" 2>&1 &
  pids+=($!)
  echo "SSR         : http://localhost:$SSR_PORT (log $LOG_DIR/ssr.log)"
else
  echo "SSR         : skipped (run 'npm run build' first)"
fi

echo "Ctrl+C to stop."
wait -n "${pids[@]}"
