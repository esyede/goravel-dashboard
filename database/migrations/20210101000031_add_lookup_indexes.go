package migrations

import (
	"strings"

	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000031AddLookupIndexes struct{}

// Signature The unique signature for the migration.
func (r *M20210101000031AddLookupIndexes) Signature() string {
	return "20210101000031_add_lookup_indexes"
}

type lookupIndex struct {
	table  string
	column string
	// foreignKey columns are indexed by MySQL already (not by Postgres or
	// SQLite); a parent's delete cascades through them.
	foreignKey bool
}

// lookupIndexes are columns queried without an index: the prune of expired
// tokens, clearing users.current_team_id when a team is deleted, plan
// subscriber counts and cascading deletes.
var lookupIndexes = []lookupIndex{
	{"auth_tokens", "expires_at", false},
	{"admin_auth_tokens", "expires_at", false},
	{"users", "current_team_id", false},
	{"auth_tokens", "user_id", true},
	{"admin_auth_tokens", "admin_id", true},
	{"team_invitations", "invited_by", true},
	{"subscriptions", "plan_id", true},
}

func (r *M20210101000031AddLookupIndexes) each(apply func(table schema.Blueprint, column string)) error {
	mysql := strings.EqualFold(facades.Orm().Query().Driver(), "mysql")
	for _, index := range lookupIndexes {
		if index.foreignKey && mysql {
			continue
		}
		if err := facades.Schema().Table(index.table, func(table schema.Blueprint) {
			apply(table, index.column)
		}); err != nil {
			return err
		}
	}

	return nil
}

// Up Run the migrations.
func (r *M20210101000031AddLookupIndexes) Up() error {
	return r.each(func(table schema.Blueprint, column string) { table.Index(column) })
}

// Down Reverse the migrations.
func (r *M20210101000031AddLookupIndexes) Down() error {
	return r.each(func(table schema.Blueprint, column string) { table.DropIndex(column) })
}
