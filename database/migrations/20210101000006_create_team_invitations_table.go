package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000006CreateTeamInvitationsTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000006CreateTeamInvitationsTable) Signature() string {
	return "20210101000006_create_team_invitations_table"
}

// Up Run the migrations.
func (r *M20210101000006CreateTeamInvitationsTable) Up() error {
	return facades.Schema().Create("team_invitations", func(table schema.Blueprint) {
		table.ID("id")
		table.UnsignedBigInteger("team_id")
		table.String("email")
		table.Jsonb("permissions")
		table.String("token_hash")
		table.UnsignedBigInteger("invited_by")
		table.Timestamp("expires_at")
		table.Timestamp("accepted_at").Nullable()
		table.TimestampsTz()
		table.Unique("token_hash")
		table.Foreign("team_id").References("id").On("teams").CascadeOnDelete()
		table.Foreign("invited_by").References("id").On("users").CascadeOnDelete()
	})
}

// Down Reverse the migrations.
func (r *M20210101000006CreateTeamInvitationsTable) Down() error {
	return facades.Schema().DropIfExists("team_invitations")
}
