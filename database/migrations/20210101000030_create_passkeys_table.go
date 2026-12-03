package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000030CreatePasskeysTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000030CreatePasskeysTable) Signature() string {
	return "20210101000030_create_passkeys_table"
}

// Up creates passkeys: WebAuthn credentials that pass the 2FA challenge in
// place of an app code. Exactly one of user_id / admin_id is set; credential
// holds the JSON credential record (public key, sign count, flags).
func (r *M20210101000030CreatePasskeysTable) Up() error {
	return facades.Schema().Create("passkeys", func(table schema.Blueprint) {
		table.ID("id")
		table.UnsignedBigInteger("user_id").Nullable()
		table.UnsignedBigInteger("admin_id").Nullable()
		table.String("name", 100)
		table.String("credential_id", 255)
		table.Text("credential")
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()
		table.Foreign("user_id").References("id").On("users").CascadeOnDelete()
		table.Foreign("admin_id").References("id").On("admins").CascadeOnDelete()
		table.Unique("credential_id")
		table.Index("user_id")
		table.Index("admin_id")
	})
}

// Down Reverse the migrations.
func (r *M20210101000030CreatePasskeysTable) Down() error {
	return facades.Schema().DropIfExists("passkeys")
}
