# Testing

```bash
./qa.sh     # templ up to date + go vet + all tests under -race
```

Tests run on MySQL/MariaDB by default (`DB_HOST`, `DB_PORT`, `DB_USERNAME`, `DB_PASSWORD`);
`DB_CONNECTION=postgres ./qa.sh` and `DB_CONNECTION=sqlite DB_DATABASE=/tmp/qa_test.db ./qa.sh`
run the same gate on the other engines. Each test package gets its own database, named after
`DB_DATABASE` (default `goravel_test`) plus the package (`goravel_test_feature`,
`goravel_test_unit`; for SQLite before the file extension), created when missing, so the packages
run side by side; no database client is needed. The name must contain "test": every wipe goes
through that guard. Without an `APP_KEY` the tests make a random one for the run.

For throwaway databases, keep their data in memory, e.g.
`docker run -d --tmpfs /var/lib/mysql -e MYSQL_ALLOW_EMPTY_PASSWORD=yes -p 3306:3306 mysql:8.4`
(`--tmpfs /var/lib/postgresql/data` for `postgres:17-alpine`). CI (`.github/workflows/ci.yml`)
runs this gate on SQLite, MySQL 8.4, MariaDB 11.4 and PostgreSQL 17, builds the container image
and fails on new known vulnerabilities (govulncheck) on every push to `main` and every pull
request. The vulnerability check also runs alone every Monday, so a new advisory is caught even
while the code does not change.

---

[← Back to README](../README.md)
