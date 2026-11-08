package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000007CreateProjectsTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000007CreateProjectsTable) Signature() string {
	return "20210101000007_create_projects_table"
}

// Up Run the migrations.
func (r *M20210101000007CreateProjectsTable) Up() error {
	return facades.Schema().Create("projects", func(table schema.Blueprint) {
		table.ID("id")
		table.UnsignedBigInteger("team_id")
		table.String("name", 120)
		table.Text("description").Nullable()
		table.TimestampsTz()
		table.Foreign("team_id").References("id").On("teams").CascadeOnDelete()
	})
}

// Down Reverse the migrations.
func (r *M20210101000007CreateProjectsTable) Down() error {
	return facades.Schema().DropIfExists("projects")
}
