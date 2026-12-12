package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000040CreatePaymentEventsTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000040CreatePaymentEventsTable) Signature() string {
	return "20210101000040_create_payment_events_table"
}

// Up creates payment_events: every word from a payment gateway about an
// invoice (callbacks, status checks) and what billing did with it, so a
// payment dispute can be traced.
func (r *M20210101000040CreatePaymentEventsTable) Up() error {
	return facades.Schema().Create("payment_events", func(table schema.Blueprint) {
		table.ID("id")
		table.String("gateway", 30)
		table.String("source", 20)
		table.UnsignedBigInteger("invoice_id").Nullable()
		table.String("reference", 100).Nullable()
		table.String("merchant_ref", 60).Nullable()
		table.String("status", 20).Nullable()
		table.UnsignedBigInteger("total_amount").Default(0)
		table.String("outcome", 30)
		table.String("message", 255).Nullable()
		table.String("ip", 45).Nullable()
		table.Text("payload").Nullable()
		table.Timestamp("created_at")
		table.Index("invoice_id")
		table.Index("created_at")
	})
}

// Down Reverse the migrations.
func (r *M20210101000040CreatePaymentEventsTable) Down() error {
	return facades.Schema().DropIfExists("payment_events")
}
