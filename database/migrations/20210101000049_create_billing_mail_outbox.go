package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000049CreateBillingMailOutbox struct{}

func (*M20210101000049CreateBillingMailOutbox) Signature() string {
	return "20210101000049_create_billing_mail_outbox"
}

func (*M20210101000049CreateBillingMailOutbox) Up() error {
	return facades.Schema().Create("billing_mail_outbox", func(table schema.Blueprint) {
		table.ID()
		table.UnsignedBigInteger("invoice_id")
		table.Foreign("invoice_id").References("id").On("invoices").CascadeOnDelete()
		table.Unique("invoice_id")
		table.String("recipient", 255)
		table.String("locale", 10)
		table.Json("data")
		table.BigInteger("available_at")
		table.Index("available_at")
	})
}

func (*M20210101000049CreateBillingMailOutbox) Down() error {
	return facades.Schema().DropIfExists("billing_mail_outbox")
}
