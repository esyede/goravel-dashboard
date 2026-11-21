#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

DB_HOST="${DB_HOST:-127.0.0.1}"
DB_PORT="${DB_PORT:-5432}"
DB_USER="${DB_USERNAME:-postgres}"
DB_NAME="goravel_test"
SSR_PORT=13714
PSQL="psql -h $DB_HOST -p $DB_PORT -U $DB_USER -d postgres"

# 1) ensure the test database exists on local Postgres
if ! $PSQL -tAc "SELECT 1 FROM pg_database WHERE datname='$DB_NAME'" | grep -q 1; then
	$PSQL -c "CREATE DATABASE $DB_NAME"
fi

# 2) frontend type check
npm run check

# 3) frontend build (client + SSR bundle — feature tests assert on SSR HTML)
npm run build

# 4) backend tests against a fresh SSR process (migrations run fresh in the test bootstrap)
node resources/bootstrap/assets/ssr.js >/dev/null 2>&1 &
ssr_pid=$!
trap 'kill $ssr_pid 2>/dev/null || true' EXIT
for _ in $(seq 1 40); do
	curl -s -o /dev/null "http://127.0.0.1:$SSR_PORT/health" && break
	sleep 0.25
done

APP_ENV=testing DB_HOST=$DB_HOST DB_PORT=$DB_PORT DB_USERNAME=$DB_USER DB_DATABASE=$DB_NAME \
	go test -p 1 ./...
