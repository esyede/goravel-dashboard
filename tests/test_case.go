package tests

import (
	"strings"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/testing"

	"goravel/bootstrap"
)

func init() {
	bootstrap.Boot()

	if facades.Config().GetString("app.env") == "testing" {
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

type TestCase struct {
	testing.TestCase
}

// TruncateAllTables wipes every table except migrations for per-test cleanup.
// The wipe statement is the only place the driver itself matters: no portable
// truncate exists. The table list always comes from the schema, never from a
// driver catalog.
func (r *TestCase) TruncateAllTables() {
	// Never let a test run wipe a real database (DB wipes are testing-only).
	if facades.Config().GetString("app.env") != "testing" {
		panic("refusing to truncate tables: run tests with APP_ENV=testing (and a test database)")
	}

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
	if len(names) == 0 {
		return
	}

	exec := func(statement string) {
		if _, err := facades.Orm().Query().Exec(statement); err != nil {
			panic(err)
		}
	}

	switch facades.Config().GetString("database.default") {
	case "postgres":
		// One statement so foreign keys cascade and identities restart.
		exec("TRUNCATE " + strings.Join(names, ", ") + " RESTART IDENTITY CASCADE")
	case "mysql":
		for _, name := range names {
			// ON DELETE CASCADE clears referencing rows, so plain deletes are
			// safe in any order. The ALTER resets the AUTO_INCREMENT counter.
			exec("DELETE FROM " + name)
			exec("ALTER TABLE " + name + " AUTO_INCREMENT = 1")
		}
	default:
		// SQLite and friends: same cascading deletes; the rowid counters live
		// in sqlite_sequence, so emptying it restarts identities at 1.
		for _, name := range names {
			exec("DELETE FROM " + name)
		}
		exec("DELETE FROM sqlite_sequence")
	}
}
