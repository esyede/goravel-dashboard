package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000038AddNameToAuthTokens struct{}

// Signature The unique signature for the migration.
func (r *M20210101000038AddNameToAuthTokens) Signature() string {
	return "20210101000038_add_name_to_auth_tokens"
}

// Up lets a signup link carry the name typed on the register form until
// the account is made.
func (r *M20210101000038AddNameToAuthTokens) Up() error {
	return facades.Schema().Table("auth_tokens", func(table schema.Blueprint) {
		table.String("name").Nullable()
	})
}

// Down Reverse the migrations.
func (r *M20210101000038AddNameToAuthTokens) Down() error {
	return facades.Schema().Table("auth_tokens", func(table schema.Blueprint) {
		table.DropColumn("name")
	})
}
