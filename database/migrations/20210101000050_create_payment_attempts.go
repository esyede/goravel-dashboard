package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000050CreatePaymentAttempts struct{}

func (*M20210101000050CreatePaymentAttempts) Signature() string {
	return "20210101000050_create_payment_attempts"
}

func (*M20210101000050CreatePaymentAttempts) Up() error {
	return facades.Schema().Create("payment_attempts", func(table schema.Blueprint) {
		table.ID()
		table.UnsignedBigInteger("invoice_id")
		table.Foreign("invoice_id").References("id").On("invoices").CascadeOnDelete()
		table.String("merchant_ref", 60)
		table.Unique("merchant_ref")
		table.Integer("attempt")
		table.String("gateway", 32)
		table.String("reference", 100).Nullable()
		table.Unique("invoice_id", "attempt")
		table.Unique("gateway", "reference")
	})
}

func (*M20210101000050CreatePaymentAttempts) Down() error {
	return facades.Schema().DropIfExists("payment_attempts")
}
