package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000004CreateTeamsTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000004CreateTeamsTable) Signature() string {
	return "20210101000004_create_teams_table"
}

// Up Run the migrations.
func (r *M20210101000004CreateTeamsTable) Up() error {
	return facades.Schema().Create("teams", func(table schema.Blueprint) {
		table.ID("id")
		table.String("name")
		table.UnsignedBigInteger("owner_id")
		table.TimestampsTz()
		table.Foreign("owner_id").References("id").On("users").CascadeOnDelete()
	})
}

// Down Reverse the migrations.
func (r *M20210101000004CreateTeamsTable) Down() error {
	return facades.Schema().DropIfExists("teams")
}
