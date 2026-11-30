package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000020CreateUserDevicesTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000020CreateUserDevicesTable) Signature() string {
	return "20210101000020_create_user_devices_table"
}

// Up creates user_devices: one row per member sign-in (a browser session).
// The session keeps the row id; revoking the row signs that session out on
// its next request. fingerprint ("browser|os") tells a new kind of device
// from a known one; revoke_token_hash backs the "this wasn't me" email link;
// trusted_until is reserved for "remember this device" on 2FA.
func (r *M20210101000020CreateUserDevicesTable) Up() error {
	return facades.Schema().Create("user_devices", func(table schema.Blueprint) {
		table.ID("id")
		table.UnsignedBigInteger("user_id")
		table.String("browser", 60)
		table.String("os", 60)
		table.String("fingerprint", 130)
		table.Text("user_agent")
		table.String("ip", 64)
		table.String("revoke_token_hash", 64).Nullable()
		table.Timestamp("last_seen_at").Nullable()
		table.Timestamp("revoked_at").Nullable()
		table.Timestamp("trusted_until").Nullable()
		table.Timestamps()
		table.Foreign("user_id").References("id").On("users").CascadeOnDelete()
		table.Index("user_id")
		table.Index("revoke_token_hash")
	})
}

// Down Reverse the migrations.
func (r *M20210101000020CreateUserDevicesTable) Down() error {
	return facades.Schema().DropIfExists("user_devices")
}
