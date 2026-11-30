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

echo "Downloading Go modules..."
go mod download

echo "Generating templ components..."
go tool templ generate

echo "Building server binary (linux/$ARCH)..."
CGO_ENABLED=0 GOOS=linux GOARCH=$ARCH go build -ldflags "-s -w" -o "bin/server-linux-$ARCH" .

echo
echo "Done: bin/server-linux-$ARCH ($(du -h "bin/server-linux-$ARCH" | cut -f1)) — static, stripped, linux/$ARCH"
echo "Ship: bin/server-linux-$ARCH + .env + storage/ — UI assets, lang and templates are embedded."
