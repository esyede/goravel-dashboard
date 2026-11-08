package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000001CreateUsersTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000001CreateUsersTable) Signature() string {
	return "20210101000001_create_users_table"
}

// Up Run the migrations.
func (r *M20210101000001CreateUsersTable) Up() error {
	return facades.Schema().Create("users", func(table schema.Blueprint) {
		table.ID("id")
		table.String("name").Default("")
		table.String("email")
		table.String("locale").Default("en")
		table.UnsignedBigInteger("current_team_id").Nullable()
		table.Timestamp("email_verified_at").Nullable()
		table.Timestamp("last_login_at").Nullable()
		table.Timestamp("suspended_at").Nullable()
		table.Timestamp("terms_accepted_at").Nullable()
		table.Text("totp_secret").Nullable()
		table.Timestamp("totp_confirmed_at").Nullable()
		table.Jsonb("recovery_codes").Nullable()
		table.TimestampsTz()
		table.Unique("email")
	})
}

// Down Reverse the migrations.
func (r *M20210101000001CreateUsersTable) Down() error {
	return facades.Schema().DropIfExists("users")
}
