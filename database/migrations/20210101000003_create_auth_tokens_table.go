package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000003CreateAuthTokensTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000003CreateAuthTokensTable) Signature() string {
	return "20210101000003_create_auth_tokens_table"
}

// Up Run the migrations.
func (r *M20210101000003CreateAuthTokensTable) Up() error {
	return facades.Schema().Create("auth_tokens", func(table schema.Blueprint) {
		table.ID("id")
		table.UnsignedBigInteger("user_id").Nullable()
		table.String("email")
		table.String("purpose")
		table.String("token_hash")
		table.Timestamp("expires_at")
		table.Timestamp("used_at").Nullable()
		table.Timestamp("created_at")
		table.Unique("token_hash")
		table.Foreign("user_id").References("id").On("users").CascadeOnDelete()
	})
}

// Down Reverse the migrations.
func (r *M20210101000003CreateAuthTokensTable) Down() error {
	return facades.Schema().DropIfExists("auth_tokens")
}
