package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

// M20210101000019DropProjectsTable removes the table behind the retired
// example projects module. 000007 stays for history, so fresh installs
// create the table and drop it again here.
type M20210101000019DropProjectsTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000019DropProjectsTable) Signature() string {
	return "20210101000019_drop_projects_table"
}

// Up Run the migrations.
func (r *M20210101000019DropProjectsTable) Up() error {
	return facades.Schema().DropIfExists("projects")
}

// Down Reverse the migrations: the empty table, exactly as 000007 made it.
func (r *M20210101000019DropProjectsTable) Down() error {
	return facades.Schema().Create("projects", func(table schema.Blueprint) {
		table.ID("id")
		table.UnsignedBigInteger("team_id")
		table.String("name", 120)
		table.Text("description").Nullable()
		table.TimestampsTz()
		table.Foreign("team_id").References("id").On("teams").CascadeOnDelete()
	})
}
