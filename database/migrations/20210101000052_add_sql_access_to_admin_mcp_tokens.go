package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000052AddSqlAccessToAdminMcpTokens struct{}

func (*M20210101000052AddSqlAccessToAdminMcpTokens) Signature() string {
	return "20210101000052_add_sql_access_to_admin_mcp_tokens"
}

func (*M20210101000052AddSqlAccessToAdminMcpTokens) Up() error {
	return facades.Schema().Table("admin_mcp_tokens", func(table schema.Blueprint) {
		table.Boolean("sql_access").Default(false)
	})
}

func (*M20210101000052AddSqlAccessToAdminMcpTokens) Down() error {
	return facades.Schema().Table("admin_mcp_tokens", func(table schema.Blueprint) {
		table.DropColumn("sql_access")
	})
}
