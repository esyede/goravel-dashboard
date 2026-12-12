package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000044CreateAdminMcpTokensTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000044CreateAdminMcpTokensTable) Signature() string {
	return "20210101000044_create_admin_mcp_tokens_table"
}

// Up keeps the tokens an admin gives an AI client to read the panel's data
// over MCP. Only the SHA-256 of a token is kept.
func (r *M20210101000044CreateAdminMcpTokensTable) Up() error {
	return facades.Schema().Create("admin_mcp_tokens", func(table schema.Blueprint) {
		table.ID()
		table.UnsignedBigInteger("admin_id")
		table.String("name", 100)
		table.String("token_hash", 64)
		table.Timestamp("last_used_at").Nullable()
		table.Timestamp("expires_at")
		table.Timestamp("created_at").Nullable()
		table.Unique("token_hash")
		table.Index("admin_id")
	})
}

// Down Reverse the migrations.
func (r *M20210101000044CreateAdminMcpTokensTable) Down() error {
	return facades.Schema().DropIfExists("admin_mcp_tokens")
}
