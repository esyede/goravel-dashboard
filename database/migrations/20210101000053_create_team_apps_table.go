package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000053CreateTeamAppsTable struct{}

func (*M20210101000053CreateTeamAppsTable) Signature() string {
	return "20210101000053_create_team_apps_table"
}

// Up keeps the applications each team switched on. Switching one off
// deletes its row and keeps the app's data.
func (*M20210101000053CreateTeamAppsTable) Up() error {
	return facades.Schema().Create("team_apps", func(table schema.Blueprint) {
		table.ID()
		table.UnsignedBigInteger("team_id")
		table.String("app", 30)
		table.UnsignedBigInteger("enabled_by").Nullable()
		table.Timestamp("created_at").Nullable()
		table.Unique("team_id", "app")
		table.Index("app")
		table.Foreign("team_id").References("id").On("teams").CascadeOnDelete()
		table.Foreign("enabled_by").References("id").On("users").NullOnDelete()
	})
}

func (*M20210101000053CreateTeamAppsTable) Down() error {
	return facades.Schema().DropIfExists("team_apps")
}
