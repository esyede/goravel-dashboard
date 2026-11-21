#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

DB_HOST="${DB_HOST:-127.0.0.1}"
DB_PORT="${DB_PORT:-5432}"
DB_USER="${DB_USERNAME:-postgres}"
DB_NAME="goravel_test"
PSQL="psql -h $DB_HOST -p $DB_PORT -U $DB_USER -d postgres"

# 1) ensure the test database exists on local Postgres
if ! $PSQL -tAc "SELECT 1 FROM pg_database WHERE datname='$DB_NAME'" | grep -q 1; then
	$PSQL -c "CREATE DATABASE $DB_NAME"
fi

# 2) frontend type check
npm run check

# 3) frontend build (feature tests assert on the built client assets)
npm run build

# 4) backend tests (migrations run fresh in the test bootstrap)
APP_ENV=testing DB_HOST=$DB_HOST DB_PORT=$DB_PORT DB_USERNAME=$DB_USER DB_DATABASE=$DB_NAME \
	go test -p 1 ./...
