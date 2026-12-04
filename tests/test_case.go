package tests

import (
	"fmt"
	"strings"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/testing"

	"goravel/app/support"
	"goravel/bootstrap"
)

func init() {
	bootstrap.Boot()

	if facades.Config().GetString("app.env") == "testing" {
		RequireTestDatabase()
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

// RequireTestDatabase panics unless the run targets a test database: every
// schema reset and table wipe goes through it, so a stray `go test` (or
// APP_ENV=testing without DB_DATABASE) can never empty the dev database.
func RequireTestDatabase() {
	if facades.Config().GetString("app.env") != "testing" {
		panic("refusing to wipe the database: run tests with APP_ENV=testing (see qa.sh)")
	}

	connection := facades.Config().GetString("database.default")
	name := facades.Config().GetString("database.connections." + connection + ".database")
	if !strings.Contains(strings.ToLower(name), "test") {
		panic(fmt.Sprintf("refusing to wipe database %q: its name must contain \"test\" (e.g. DB_DATABASE=goravel_test)", name))
	}
}

type TestCase struct {
	testing.TestCase
}

// TruncateAllTables wipes every table except migrations for per-test cleanup.
// The wipe statement is the only place the driver itself matters: no portable
// truncate exists. The table list always comes from the schema, never from a
// driver catalog.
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

	exec := func(statement string) {
		if _, err := facades.Orm().Query().Exec(statement); err != nil {
			panic(err)
		}
	}

	// Driver names are the packages' own ("PostgreSQL", "MySQL", "SQLite").
	switch strings.ToLower(facades.Orm().Query().Driver()) {
	case "postgresql":
		// One statement so foreign keys cascade and identities restart.
		exec("TRUNCATE " + strings.Join(names, ", ") + " RESTART IDENTITY CASCADE")
	case "mysql":
		// Not every foreign key cascades (subscriptions.plan_id), so the
		// checks are off while the tables are emptied in any order. The
		// ALTER resets the AUTO_INCREMENT counter.
		exec("SET FOREIGN_KEY_CHECKS = 0")
		defer exec("SET FOREIGN_KEY_CHECKS = 1")
		for _, name := range names {
			exec("DELETE FROM " + name)
			exec("ALTER TABLE " + name + " AUTO_INCREMENT = 1")
		}
	default:
		// SQLite and friends: foreign keys off for the wipe (see MySQL); the
		// rowid counters live in sqlite_sequence, so emptying it restarts
		// identities at 1.
		exec("PRAGMA foreign_keys = OFF")
		defer exec("PRAGMA foreign_keys = ON")
		for _, name := range names {
			exec("DELETE FROM " + name)
		}
		exec("DELETE FROM sqlite_sequence")
	}
}
