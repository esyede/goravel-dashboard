#!/usr/bin/env bash
# Development server: Go app with hot reload (air regenerates templ and
# rebuilds on every change to .go/.templ/lang/assets). No Node.js needed.
set -euo pipefail

cd "$(dirname "$0")"
export PATH="/usr/local/go/bin:$HOME/go/bin:$PATH"

command -v go >/dev/null || { echo "go not found"; exit 1; }

[ -f .env ] || { echo "Creating .env from .env.example"; cp .env.example .env; }
echo "Downloading Go modules (first run takes minutes, later runs are instant)..."
go mod download

if ! command -v air >/dev/null; then
	echo "Installing air (Go hot reload)..."
	go install github.com/air-verse/air@latest
fi

echo "App: http://localhost:${APP_PORT:-3000}  (Ctrl+C to stop)"
exec air
