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
		if err := facades.Artisan().Call("--no-ansi migrate:fresh"); err != nil {
			panic(err)
		}
	}
}

type TestCase struct {
	testing.TestCase
}

// TruncateAllTables wipes every table except migrations for per-test cleanup.
func (r *TestCase) TruncateAllTables() {
	var rows []struct {
		Tablename string
	}

	if err := facades.Orm().Query().Raw(
		"SELECT tablename FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'migrations'",
	).Get(&rows); err != nil {
		panic(err)
	}

	for _, row := range rows {
		table := strings.Trim(row.Tablename, `"`)
		if _, err := facades.Orm().Query().Exec("TRUNCATE TABLE " + table + " RESTART IDENTITY CASCADE"); err != nil {
			panic(err)
		}
	}
}
