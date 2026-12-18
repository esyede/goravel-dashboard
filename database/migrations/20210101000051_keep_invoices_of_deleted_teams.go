package migrations

import (
	"fmt"
	"strings"

	"github.com/goravel/framework/facades"
)

type M20210101000051KeepInvoicesOfDeletedTeams struct{}

func (*M20210101000051KeepInvoicesOfDeletedTeams) Signature() string {
	return "20210101000051_keep_invoices_of_deleted_teams"
}

// Up keeps invoices, the financial record, when their team is deleted:
// team_id becomes nullable and is set to NULL instead of cascading, and
// team_name keeps the name the invoice was billed under.
func (*M20210101000051KeepInvoicesOfDeletedTeams) Up() error {
	var statements []string
	switch strings.ToLower(facades.Schema().Orm().Query().Driver()) {
	case "sqlite":
		if err := rebuildSQLiteInvoices(true); err != nil {
			return err
		}
	case "postgresql":
		statements = []string{
			"ALTER TABLE invoices DROP CONSTRAINT invoices_team_id_foreign",
			"ALTER TABLE invoices ALTER COLUMN team_id DROP NOT NULL",
			"ALTER TABLE invoices ADD CONSTRAINT invoices_team_id_foreign FOREIGN KEY (team_id) REFERENCES teams (id) ON DELETE SET NULL",
			"ALTER TABLE invoices ADD COLUMN team_name varchar(255) NULL",
		}
	default:
		statements = []string{
			"ALTER TABLE invoices DROP FOREIGN KEY invoices_team_id_foreign",
			"ALTER TABLE invoices MODIFY team_id BIGINT UNSIGNED NULL",
			"ALTER TABLE invoices ADD CONSTRAINT invoices_team_id_foreign FOREIGN KEY (team_id) REFERENCES teams (id) ON DELETE SET NULL",
			"ALTER TABLE invoices ADD COLUMN team_name VARCHAR(255) NULL",
		}
	}
	statements = append(statements, "UPDATE invoices SET team_name = (SELECT name FROM teams WHERE teams.id = invoices.team_id)")
	for _, statement := range statements {
		if err := facades.Schema().Sql(statement); err != nil {
			return err
		}
	}
	return nil
}

// Down restores the cascade; invoices whose team is gone go with it.
func (*M20210101000051KeepInvoicesOfDeletedTeams) Down() error {
	statements := []string{"DELETE FROM invoices WHERE team_id IS NULL"}
	switch strings.ToLower(facades.Schema().Orm().Query().Driver()) {
	case "sqlite":
		if err := facades.Schema().Sql(statements[0]); err != nil {
			return err
		}
		return rebuildSQLiteInvoices(false)
	case "postgresql":
		statements = append(statements,
			"ALTER TABLE invoices DROP CONSTRAINT invoices_team_id_foreign",
			"ALTER TABLE invoices DROP COLUMN team_name",
			"ALTER TABLE invoices ALTER COLUMN team_id SET NOT NULL",
			"ALTER TABLE invoices ADD CONSTRAINT invoices_team_id_foreign FOREIGN KEY (team_id) REFERENCES teams (id) ON DELETE CASCADE",
		)
	default:
		statements = append(statements,
			"ALTER TABLE invoices DROP FOREIGN KEY invoices_team_id_foreign",
			"ALTER TABLE invoices DROP COLUMN team_name",
			"ALTER TABLE invoices MODIFY team_id BIGINT UNSIGNED NOT NULL",
			"ALTER TABLE invoices ADD CONSTRAINT invoices_team_id_foreign FOREIGN KEY (team_id) REFERENCES teams (id) ON DELETE CASCADE",
		)
	}
	for _, statement := range statements {
		if err := facades.Schema().Sql(statement); err != nil {
			return err
		}
	}
	return nil
}

// rebuildSQLiteInvoices swaps the invoices table for a copy with the team
// key changed, as SQLite cannot alter a constraint in place. The migration
// runs in a transaction, where foreign keys cannot be switched off, so the
// rows of the tables that cascade from invoices are kept aside while the
// old table is dropped, and put back.
func rebuildSQLiteInvoices(keep bool) error {
	query := facades.Schema().Orm().Query()
	var table struct{ SQL string }
	if err := query.Raw("SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'invoices'").Scan(&table); err != nil {
		return err
	}
	var indexes []struct{ SQL string }
	if err := query.Raw("SELECT sql FROM sqlite_master WHERE type = 'index' AND tbl_name = 'invoices' AND sql IS NOT NULL").Scan(&indexes); err != nil {
		return err
	}
	var sequence struct{ Seq int64 }
	if err := query.Raw("SELECT seq FROM sqlite_sequence WHERE name = 'invoices'").Scan(&sequence); err != nil {
		return err
	}

	type swap struct{ from, to string }
	swaps := []swap{
		{`CREATE TABLE "invoices"`, `CREATE TABLE "invoices_rebuilt"`},
		{`"team_id" integer not null`, `"team_id" integer null`},
		{`, foreign key("team_id") references "teams"("id") on delete cascade`, `, "team_name" varchar null, foreign key("team_id") references "teams"("id") on delete set null`},
	}
	if !keep {
		swaps = []swap{
			{`CREATE TABLE "invoices"`, `CREATE TABLE "invoices_rebuilt"`},
			{`"team_id" integer null`, `"team_id" integer not null`},
			{`, "team_name" varchar null, foreign key("team_id") references "teams"("id") on delete set null`, `, foreign key("team_id") references "teams"("id") on delete cascade`},
		}
	}
	ddl := table.SQL
	for _, s := range swaps {
		if !strings.Contains(ddl, s.from) {
			return fmt.Errorf("invoices schema is not as expected: %q not found", s.from)
		}
		ddl = strings.Replace(ddl, s.from, s.to, 1)
	}

	// The new table lists the old columns in order, team_name last.
	copyRows := "INSERT INTO invoices_rebuilt SELECT *, NULL FROM invoices"
	if !keep {
		var columns []struct{ Name string }
		if err := query.Raw("SELECT name FROM pragma_table_info('invoices') WHERE name <> 'team_name'").Scan(&columns); err != nil {
			return err
		}
		names := make([]string, len(columns))
		for i, column := range columns {
			names[i] = `"` + column.Name + `"`
		}
		copyRows = "INSERT INTO invoices_rebuilt SELECT " + strings.Join(names, ", ") + " FROM invoices"
	}

	statements := []string{"PRAGMA defer_foreign_keys = ON", ddl, copyRows}
	statements = append(statements,
		"CREATE TEMP TABLE kept_payment_attempts AS SELECT * FROM payment_attempts",
		"CREATE TEMP TABLE kept_billing_mail_outbox AS SELECT * FROM billing_mail_outbox",
		"DROP TABLE invoices",
		"ALTER TABLE invoices_rebuilt RENAME TO invoices",
		"INSERT INTO payment_attempts SELECT * FROM temp.kept_payment_attempts",
		"INSERT INTO billing_mail_outbox SELECT * FROM temp.kept_billing_mail_outbox",
		"DROP TABLE temp.kept_payment_attempts",
		"DROP TABLE temp.kept_billing_mail_outbox",
	)
	for _, index := range indexes {
		statements = append(statements, index.SQL)
	}
	if sequence.Seq > 0 {
		statements = append(statements, fmt.Sprintf("UPDATE sqlite_sequence SET seq = %d WHERE name = 'invoices'", sequence.Seq))
	}
	for _, statement := range statements {
		if err := facades.Schema().Sql(statement); err != nil {
			return fmt.Errorf("rebuild invoices: %w", err)
		}
	}
	return nil
}
