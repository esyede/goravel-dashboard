package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000005CreateTeamUserTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000005CreateTeamUserTable) Signature() string {
	return "20210101000005_create_team_user_table"
}

// Up Run the migrations.
func (r *M20210101000005CreateTeamUserTable) Up() error {
	return facades.Schema().Create("team_user", func(table schema.Blueprint) {
		table.ID("id")
		table.UnsignedBigInteger("team_id")
		table.UnsignedBigInteger("user_id")
		table.String("role", 20)
		table.TimestampsTz()
		// One team per user (D3): a user owns or joins exactly one team.
		table.Unique("user_id")
		table.Foreign("team_id").References("id").On("teams").CascadeOnDelete()
		table.Foreign("user_id").References("id").On("users").CascadeOnDelete()
	})
}

// Down Reverse the migrations.
func (r *M20210101000005CreateTeamUserTable) Down() error {
	return facades.Schema().DropIfExists("team_user")
}
