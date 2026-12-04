package migrations

import (
	"strings"

	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000033AddActivityCategory struct{}

// Signature The unique signature for the migration.
func (r *M20210101000033AddActivityCategory) Signature() string {
	return "20210101000033_add_activity_category"
}

// Up stores each entry's category (the part of the action before the first
// dot: "auth" for "auth.login") in its own indexed column. Filtering by
// category was `action = ? OR action LIKE 'cat.%'`, which no index serves
// (on Postgres a LIKE prefix needs a C collation), so a rare category
// walked the whole table.
//
// The indexes match the audit views' filters, each ending in id so the
// newest rows come straight off the index (ORDER BY id DESC, no sort):
// category alone and within a team, actor type, and the date range
// (created_at, id) replacing the single created_at index.
func (r *M20210101000033AddActivityCategory) Up() error {
	if err := facades.Schema().Table("activity_logs", func(table schema.Blueprint) {
		table.String("category", 50).Default("")
	}); err != nil {
		return err
	}

	prefix := "CASE WHEN instr(action, '.') > 0 THEN substr(action, 1, instr(action, '.') - 1) ELSE action END"
	// Through the schema: the migration runs in a transaction, and a query
	// on another connection would wait on that transaction's table lock.
	switch strings.ToLower(facades.Schema().Orm().Query().Driver()) {
	case "postgresql":
		prefix = "split_part(action, '.', 1)"
	case "mysql":
		prefix = "SUBSTRING_INDEX(action, '.', 1)"
	}
	if err := facades.Schema().Sql("UPDATE activity_logs SET category = " + prefix); err != nil {
		return err
	}

	return facades.Schema().Table("activity_logs", func(table schema.Blueprint) {
		table.Index("category", "id")
		table.Index("team_id", "category", "id")
		table.Index("actor_type", "id")
		table.Index("created_at", "id")
		table.DropIndex("created_at")
	})
}

// Down drops the column and restores the single created_at index.
func (r *M20210101000033AddActivityCategory) Down() error {
	if err := facades.Schema().Table("activity_logs", func(table schema.Blueprint) {
		table.Index("created_at")
		table.DropIndex("created_at", "id")
		table.DropIndex("actor_type", "id")
		table.DropIndex("team_id", "category", "id")
		table.DropIndex("category", "id")
	}); err != nil {
		return err
	}

	return facades.Schema().Table("activity_logs", func(table schema.Blueprint) {
		table.DropColumn("category")
	})
}
