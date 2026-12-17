package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000026CreatePaymentChannelsTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000026CreatePaymentChannelsTable) Signature() string {
	return "20210101000026_create_payment_channels_table"
}

// Up creates payment_channels (D25): the ways members can pay, managed by
// admins. Each channel has our code (what members and invoices see) and is
// routed to one gateway with that gateway's own code, so a channel can move
// to another provider, or be switched off for maintenance, without members
// noticing. The fee is what members are shown; the real fee comes from the
// gateway when a payment is opened. expiry_max (minutes) bounds how long a
// payment stays open (e.g. QRIS 60); 0 = the gateway's default. icon is an
// https URL (imported) or a small uploaded image as a data: URL.
func (r *M20210101000026CreatePaymentChannelsTable) Up() error {
	return facades.Schema().Create("payment_channels", func(table schema.Blueprint) {
		table.ID("id")
		table.String("code", 40)
		table.String("name", 100)
		table.String("description", 500).Nullable()
		table.Enum("group_name", []any{"Virtual Account", "Bank Transfer", "QRIS", "E-Wallet", "Convenience Store", "Crypto", "Other"})
		table.String("gateway", 30)
		table.String("gateway_code", 60)
		table.UnsignedBigInteger("fee_flat").Default(0)
		table.String("fee_percent", 10).Default("0")
		table.UnsignedBigInteger("fee_min").Default(0)    // 0 = no minimum
		table.UnsignedBigInteger("fee_max").Default(0)    // 0 = no maximum
		table.UnsignedBigInteger("min_amount").Default(0) // 0 = no limit
		table.UnsignedBigInteger("max_amount").Default(0) // 0 = no limit
		table.Integer("expiry_min").Default(0)            // minutes, 0 = gateway default
		table.Integer("expiry_max").Default(0)            // minutes, 0 = gateway default
		table.Text("icon").Nullable()
		table.Integer("sort_order").Default(0)
		table.Boolean("is_active").Default(true)
		table.Timestamps()
		table.Unique("code")
		table.Index("is_active", "sort_order")
	})
}

// Down Reverse the migrations.
func (r *M20210101000026CreatePaymentChannelsTable) Down() error {
	return facades.Schema().DropIfExists("payment_channels")
}
