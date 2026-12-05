package tests

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"strings"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/testing"
	sqlite3 "github.com/ncruces/go-sqlite3"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"

	"goravel/app/support"
	"goravel/bootstrap"
	"goravel/bootstrap/testdb"
)

func init() {
	cacheCompiledSQLite()
	bootstrap.Boot()

	if facades.Config().GetString("app.env") == "testing" {
		RequireTestDatabase()
		// Packages run side by side, each on its own database (testdb): one
		// still on the shared name would wipe the others' tables mid-test.
		if testdb.Database != "" && testDatabase() != testdb.Database {
			panic(fmt.Sprintf("tests: the app uses database %q, not this package's %q: goravel/bootstrap/testdb must initialize before goravel/config", testDatabase(), testdb.Database))
		}
		// CI has no .env: without a key, encrypted settings, signed cookies
		// and the backup archive all fail. A random one lives for this run.
		if facades.Config().GetString("app.key") == "" {
			facades.Config().Add("app.key", testAppKey())
		}
		// Seed the schema first when it is empty: migrate:fresh on an empty
		// database trips a MySQL/MariaDB grammar quirk (DROP TABLE without
		// tables fails, and the FOREIGN_KEY_CHECKS=0 sent before it stays on
		// the pooled connection after the rollback, silently disabling
		// ON DELETE CASCADE for later queries).
		if tables, err := facades.Schema().GetTables(); err == nil && len(tables) == 0 {
			if err := facades.Artisan().Call("--no-ansi migrate"); err != nil {
				panic(err)
			}
		}
		if err := facades.Artisan().Call("--no-ansi migrate:fresh"); err != nil {
			panic(err)
		}
	}
}

// cacheCompiledSQLite keeps the SQLite driver's compiled WebAssembly on
// disk. Every test binary compiled it again on its first connection: a few
// seconds each under -race. The settings are the driver's defaults (see
// go-sqlite3's compileSQLite) plus the cache; wazero keys the cache by its
// version, the CPU and the module, and writes entries atomically, so runs
// side by side share it safely. Without a cache directory nothing changes.
func cacheCompiledSQLite() {
	base, err := os.UserCacheDir()
	if err != nil {
		return
	}
	cache, err := wazero.NewCompilationCacheWithDir(filepath.Join(base, "goravel-starter-kit", "wazero"))
	if err != nil {
		return
	}
	pages := uint32(4096) // 256MB
	if bits.UintSize < 64 {
		pages = 512 // 32MB
	}
	sqlite3.RuntimeConfig = wazero.NewRuntimeConfig().
		WithMemoryLimitPages(pages).
		WithCoreFeatures(api.CoreFeaturesV2).
		WithCompilationCache(cache)
}

// testAppKey is a random 32-character APP_KEY for one test run.
func testAppKey() string {
	key := make([]byte, 16)
	if _, err := rand.Read(key); err != nil {
		panic(err)
	}

	return hex.EncodeToString(key)
}

// RequireTestDatabase panics unless the run targets a test database: every
// schema reset and table wipe goes through it, so a stray `go test` (or
// APP_ENV=testing without DB_DATABASE) can never empty the dev database.
func RequireTestDatabase() {
	if facades.Config().GetString("app.env") != "testing" {
		panic("refusing to wipe the database: run tests with APP_ENV=testing (see qa.sh)")
	}

	name := testDatabase()
	if !strings.Contains(strings.ToLower(name), "test") {
		panic(fmt.Sprintf("refusing to wipe database %q: its name must contain \"test\" (e.g. DB_DATABASE=goravel_test)", name))
	}
}

// testDatabase is the database the app's default connection uses.
func testDatabase() string {
	connection := facades.Config().GetString("database.default")

	return facades.Config().GetString("database.connections." + connection + ".database")
}

type TestCase struct {
	testing.TestCase
}

// TruncateAllTables empties every table a test wrote to (all but
// migrations), for per-test cleanup.
//
// One query finds the tables that hold rows; only those are emptied. Wiping
// all of them cost 25-60 ms a test on MySQL, MariaDB and Postgres, most of
// the suite's time. Identities restart on Postgres (with the TRUNCATE) and
// SQLite, but not on MySQL/MariaDB, where resetting AUTO_INCREMENT is DDL
// and took two thirds of the wipe: no test may rely on ids starting at 1
// (unequal ids across tables also expose a user id passed for a team id).
//
// Everything runs on one connection held for the wipe: the foreign key
// switch (MySQL, SQLite) is per connection, and a pooled connection could
// otherwise be left with the checks off, silently disabling ON DELETE
// CASCADE for later tests.
//
// The wipe statements are the only place the driver itself matters: no
// portable truncate exists. The table list always comes from the schema,
// never from a driver catalog.
func (r *TestCase) TruncateAllTables() {
	RequireTestDatabase()

	tables, err := facades.Schema().GetTables()
	if err != nil {
		panic(err)
	}

	names := make([]string, 0, len(tables))
	for _, table := range tables {
		if table.Name != "migrations" {
			names = append(names, table.Name)
		}
	}
	// Cached values (settings, dashboard aggregates, …) must not outlive the
	// rows they were read from.
	defer func() { _ = facades.Cache().Flush(); support.ForgetDisplayZone() }()
	if len(names) == 0 {
		return
	}

	db, err := facades.Orm().DB()
	if err != nil {
		panic(err)
	}
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		panic(err)
	}
	defer func() { _ = conn.Close() }()
	exec := func(statement string) {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			panic(err)
		}
	}

	used := tablesWithRows(ctx, conn, names)

	// Driver names are the packages' own ("PostgreSQL", "MySQL", "SQLite").
	switch strings.ToLower(facades.Orm().Query().Driver()) {
	case "postgresql":
		if len(used) > 0 {
			// One statement so foreign keys cascade and identities restart.
			exec("TRUNCATE " + strings.Join(used, ", ") + " RESTART IDENTITY CASCADE")
		}
	case "mysql":
		if len(used) > 0 {
			// Not every foreign key cascades (subscriptions.plan_id), so the
			// checks are off while the tables are emptied in any order.
			exec("SET FOREIGN_KEY_CHECKS = 0")
			defer exec("SET FOREIGN_KEY_CHECKS = 1")
			for _, name := range used {
				exec("DELETE FROM " + name)
			}
		}
	default:
		// SQLite and friends: foreign keys off for the wipe (see MySQL); the
		// rowid counters live in sqlite_sequence, so emptying it restarts
		// every identity at 1.
		exec("PRAGMA foreign_keys = OFF")
		defer exec("PRAGMA foreign_keys = ON")
		for _, name := range used {
			exec("DELETE FROM " + name)
		}
		exec("DELETE FROM sqlite_sequence")
	}
}

// tablesWithRows returns the tables of names that hold at least one row, in
// one round trip: a single row with one EXISTS per table (portable to every
// engine, unlike LIMIT inside UNION branches).
func tablesWithRows(ctx context.Context, conn *sql.Conn, names []string) []string {
	columns := make([]string, len(names))
	for i, name := range names {
		columns[i] = fmt.Sprintf("CASE WHEN EXISTS (SELECT 1 FROM %s) THEN 1 ELSE 0 END AS t%d", name, i)
	}
	flags := make([]int64, len(names))
	targets := make([]any, len(names))
	for i := range flags {
		targets[i] = &flags[i]
	}
	if err := conn.QueryRowContext(ctx, "SELECT "+strings.Join(columns, ", ")).Scan(targets...); err != nil {
		panic(err)
	}

	used := make([]string, 0, len(names))
	for i, name := range names {
		if flags[i] == 1 {
			used = append(used, name)
		}
	}

	return used
}
