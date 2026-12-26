#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

# Every supported engine: mysql (MySQL or MariaDB), postgres, sqlite.
DB_CONNECTION="${DB_CONNECTION:-mysql}"
DB_HOST="${DB_HOST:-127.0.0.1}"
DB_NAME="${DB_DATABASE:-goravel_test}"

# Port and user defaults follow the engine (3306/root vs 5432/postgres).
if [ "$DB_CONNECTION" = "postgres" ]; then
	DB_PORT="${DB_PORT:-5432}"
	DB_USER="${DB_USERNAME:-postgres}"
else
	DB_PORT="${DB_PORT:-3306}"
	DB_USER="${DB_USERNAME:-root}"
fi

# 1) databases: each test package uses its own, $DB_NAME_<package>
#    (goravel_test_feature, goravel_test_unit), which the test bootstrap
#    creates when missing (bootstrap/testdb); no database client needed.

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

# 4) tests under the race detector (migrations run fresh in the test
#    bootstrap), the packages side by side: each has its own database.
#    -count=1: Go does not see the DB_* read at init, so it would answer one
#    engine with the cached result of another
APP_ENV=testing DB_CONNECTION=$DB_CONNECTION DB_HOST=$DB_HOST DB_PORT=$DB_PORT DB_USERNAME=$DB_USER DB_DATABASE=$DB_NAME \
	go test -race -count=1 ./...
