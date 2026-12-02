#!/bin/sh
set -e

# Started as root: give the storage volume to the app user (volumes made by
# an older image are root-owned), then re-run this script as that user.
if [ "$(id -u)" = "0" ]; then
	chown -R app:app /app/storage
	exec su-exec app "$0" "$@"
fi

# Apply pending migrations before serving (never destructive).
if [ "${RUN_MIGRATIONS:-true}" = "true" ] && [ "$1" = "./server" ] && [ "$#" -eq 1 ]; then
	./server artisan migrate
fi

exec "$@"
