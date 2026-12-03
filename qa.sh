#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

DB_CONNECTION="${DB_CONNECTION:-postgres}"
DB_HOST="${DB_HOST:-127.0.0.1}"
DB_NAME="${DB_DATABASE:-goravel_test}"

# Port and user defaults follow the engine (5432/postgres vs 3306/root).
if [ "$DB_CONNECTION" = "mysql" ]; then
	DB_PORT="${DB_PORT:-3306}"
	DB_USER="${DB_USERNAME:-root}"
else
	DB_PORT="${DB_PORT:-5432}"
	DB_USER="${DB_USERNAME:-postgres}"
fi

# 1) ensure the test database exists (Postgres/MySQL; sqlite creates its own file)
if [ "$DB_CONNECTION" = "postgres" ]; then
	PSQL="psql -h $DB_HOST -p $DB_PORT -U $DB_USER -d postgres"
	if ! $PSQL -tAc "SELECT 1 FROM pg_database WHERE datname='$DB_NAME'" | grep -q 1; then
		$PSQL -c "CREATE DATABASE $DB_NAME"
	fi
elif [ "$DB_CONNECTION" = "mysql" ]; then
	mysql -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" ${DB_PASSWORD:+-p"$DB_PASSWORD"} \
		-e "CREATE DATABASE IF NOT EXISTS $DB_NAME CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"
fi

# 2) templ: the generated code is committed (a plain `go build` needs no
#    codegen), so it must match the .templ sources
templ_sum() { cat app/views/*_templ.go | (sha256sum 2>/dev/null || shasum -a 256) | cut -d' ' -f1; }
before=$(templ_sum)
go tool templ generate
if [ "$before" != "$(templ_sum)" ]; then
	echo "app/views/*_templ.go were stale and have been regenerated: review and commit them" >&2
	exit 1
fi

# 3) static checks
unformatted=$(gofmt -l app bootstrap config database routes tests ./*.go)
if [ -n "$unformatted" ]; then
	echo "gofmt needed on:" >&2
	echo "$unformatted" >&2
	exit 1
fi
go vet ./...

# 4) tests under the race detector (migrations run fresh in the test bootstrap)
APP_ENV=testing DB_CONNECTION=$DB_CONNECTION DB_HOST=$DB_HOST DB_PORT=$DB_PORT DB_USERNAME=$DB_USER DB_DATABASE=$DB_NAME \
	go test -race -p 1 ./...
