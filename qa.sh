#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

# The engines the app targets: mysql (MySQL or MariaDB) and sqlite.
DB_CONNECTION="${DB_CONNECTION:-mysql}"
DB_HOST="${DB_HOST:-127.0.0.1}"
DB_PORT="${DB_PORT:-3306}"
DB_USER="${DB_USERNAME:-root}"
DB_NAME="${DB_DATABASE:-goravel_test}"

# 1) ensure the test database exists (sqlite creates its own file). The
#    mysql or mariadb client creates it; without either, it must exist.
if [ "$DB_CONNECTION" = "mysql" ]; then
	client=$(command -v mysql || command -v mariadb || true)
	if [ -n "$client" ]; then
		"$client" -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" ${DB_PASSWORD:+-p"$DB_PASSWORD"} \
			-e "CREATE DATABASE IF NOT EXISTS $DB_NAME CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"
	else
		echo "no mysql/mariadb client: assuming database $DB_NAME exists" >&2
	fi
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
