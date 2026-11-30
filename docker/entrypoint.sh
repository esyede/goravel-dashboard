#!/bin/sh
set -e

# Apply pending migrations before serving (never destructive).
if [ "${RUN_MIGRATIONS:-true}" = "true" ] && [ "$1" = "./server" ] && [ "$#" -eq 1 ]; then
	./server artisan migrate
fi

exec "$@"
