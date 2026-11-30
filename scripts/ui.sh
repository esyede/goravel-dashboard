#!/usr/bin/env sh
# Regenerates the templ components (app/views/*_templ.go). No Node.js and no
# CSS build: the UI is AdminLTE Lite (public/ui/vendor) + htmx + Alpine.
#   scripts/ui.sh          generate once
#   scripts/ui.sh watch    regenerate on change (run next to ./air.sh)
set -eu

cd "$(dirname "$0")/.."

if [ "${1:-}" = "watch" ]; then
	exec go tool templ generate --watch
fi

go tool templ generate
