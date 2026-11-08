package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000009CreateAdminAuthTokensTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000009CreateAdminAuthTokensTable) Signature() string {
	return "20210101000009_create_admin_auth_tokens_table"
}

// Up Run the migrations.
func (r *M20210101000009CreateAdminAuthTokensTable) Up() error {
	return facades.Schema().Create("admin_auth_tokens", func(table schema.Blueprint) {
		table.ID("id")
		table.UnsignedBigInteger("admin_id").Nullable()
		table.String("email")
		table.String("token_hash")
		table.Timestamp("expires_at")
		table.Timestamp("used_at").Nullable()
		table.Timestamp("created_at")
		table.Unique("token_hash")
		table.Foreign("admin_id").References("id").On("admins").CascadeOnDelete()
	})
}

// Down Reverse the migrations.
func (r *M20210101000009CreateAdminAuthTokensTable) Down() error {
	return facades.Schema().DropIfExists("admin_auth_tokens")
}
