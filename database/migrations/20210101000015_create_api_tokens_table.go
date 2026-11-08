package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000015CreateApiTokensTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000015CreateApiTokensTable) Signature() string {
	return "20210101000015_create_api_tokens_table"
}

// Up Run the migrations (§5 api_tokens).
func (r *M20210101000015CreateApiTokensTable) Up() error {
	return facades.Schema().Create("api_tokens", func(table schema.Blueprint) {
		table.ID("id")
		table.UnsignedBigInteger("user_id")
		table.UnsignedBigInteger("team_id")
		table.String("name")
		table.String("token_hash")
		table.Timestamp("last_used_at").Nullable()
		table.Timestamp("expires_at").Nullable()
		table.Timestamp("revoked_at").Nullable()
		table.Timestamp("created_at")
		table.Unique("token_hash")
		table.Foreign("user_id").References("id").On("users").CascadeOnDelete()
		table.Foreign("team_id").References("id").On("teams")
		table.Index("team_id")
		table.Index("user_id", "team_id")
	})
}

// Down Reverse the migrations.
func (r *M20210101000015CreateApiTokensTable) Down() error {
	return facades.Schema().DropIfExists("api_tokens")
}
