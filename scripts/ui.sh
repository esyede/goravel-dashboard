#!/usr/bin/env sh
# Builds the Go-only UI (templ + Tailwind standalone CLI) — no Node.js needed.
#   scripts/ui.sh          generate templ code + build public/ui/app.css (minified)
#   scripts/ui.sh watch    regenerate both on change (run next to `go run .` / air)
set -eu

cd "$(dirname "$0")/.."

TAILWIND_VERSION=4.3.5

case "$(uname -s)-$(uname -m)" in
	Darwin-arm64) platform=macos-arm64; sum=f3f4f5d1727e2b693b8f1c9a1492b5dd87008c86ea286bee1589cb458e6235fc ;;
	Darwin-x86_64) platform=macos-x64; sum=a63702686a3ed048b3135d84a73be49ea9d47f880c9b20e54b3ef60934ad8cdf ;;
	Linux-aarch64 | Linux-arm64)
		if [ -f /etc/alpine-release ]; then
			platform=linux-arm64-musl; sum=564dad3028c029b0c69042c66a7a79873ed7289b73fcb7b37973fbf79cb9a32f
		else
			platform=linux-arm64; sum=ffcd0d21dbd7c605dc12743ff0c0b47debc963c86b399674084c1c8f2c96ecad
		fi ;;
	Linux-x86_64)
		if [ -f /etc/alpine-release ]; then
			platform=linux-x64-musl; sum=bb050edd13f15006d872a9bb1772b908618a8df6806d30bf095cba26a09e640b
		else
			platform=linux-x64; sum=e47695cee3f0d90623a91f3939b08bdee610eb5ad99340adff9d4145b284d6cc
		fi ;;
	*) echo "unsupported platform: $(uname -s)-$(uname -m)" >&2; exit 1 ;;
esac

tailwind="bin/tailwindcss-$TAILWIND_VERSION-$platform"
if [ ! -x "$tailwind" ]; then
	mkdir -p bin
	echo "Downloading Tailwind CSS $TAILWIND_VERSION ($platform)..."
	url="https://github.com/tailwindlabs/tailwindcss/releases/download/v$TAILWIND_VERSION/tailwindcss-$platform"
	if command -v curl >/dev/null; then
		curl -fsSL -o "$tailwind.tmp" "$url"
	else
		wget -qO "$tailwind.tmp" "$url"
	fi
	actual=$( (sha256sum "$tailwind.tmp" 2>/dev/null || shasum -a 256 "$tailwind.tmp") | cut -d' ' -f1)
	if [ "$actual" != "$sum" ]; then
		rm -f "$tailwind.tmp"
		echo "checksum mismatch for tailwindcss-$platform" >&2
		exit 1
	fi
	chmod +x "$tailwind.tmp"
	mv "$tailwind.tmp" "$tailwind"
fi

if [ "${1:-}" = "watch" ]; then
	go tool templ generate --watch &
	exec "$tailwind" -i resources/css/ui.css -o public/ui/app.css --watch
fi

go tool templ generate
"$tailwind" -i resources/css/ui.css -o public/ui/app.css --minify
