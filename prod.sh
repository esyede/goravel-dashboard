#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"
export PATH="/usr/local/go/bin:$HOME/go/bin:$PATH"

# Usage: ./prod.sh [arch] — GOARCH target, default amd64 (x86-64).
ARCH="${1:-amd64}"
case "$ARCH" in
	x86_64) ARCH=amd64 ;;
	aarch64) ARCH=arm64 ;;
esac

command -v go >/dev/null || { echo "go not found"; exit 1; }
command -v node >/dev/null || { echo "node not found"; exit 1; }
command -v npm >/dev/null || { echo "npm not found"; exit 1; }

echo "Installing npm deps (clean, from lockfile)..."
npm ci

echo "Building frontend assets..."
npm run build

echo "Downloading Go modules..."
go mod download

echo "Building server binary (linux/$ARCH)..."
CGO_ENABLED=0 GOOS=linux GOARCH=$ARCH go build -ldflags "-s -w" -o "bin/server-linux-$ARCH" .

echo
echo "Done: bin/server-linux-$ARCH ($(du -h "bin/server-linux-$ARCH" | cut -f1)) — static, stripped, linux/$ARCH"
echo "Ship: bin/server-linux-$ARCH + .env + storage/ — lang, views and public/build are embedded."
