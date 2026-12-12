package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000041AddInvoicesGatewayCheckedAt struct{}

// Signature The unique signature for the migration.
func (r *M20210101000041AddInvoicesGatewayCheckedAt) Signature() string {
	return "20210101000041_add_invoices_gateway_checked_at"
}

// Up records when the heartbeat last asked the gateway about an open
// payment, so a lost callback is caught without asking about every invoice
// every run.
func (r *M20210101000041AddInvoicesGatewayCheckedAt) Up() error {
	return facades.Schema().Table("invoices", func(table schema.Blueprint) {
		table.Timestamp("gateway_checked_at").Nullable()
	})
}

// Down Reverse the migrations.
func (r *M20210101000041AddInvoicesGatewayCheckedAt) Down() error {
	return facades.Schema().Table("invoices", func(table schema.Blueprint) {
		table.DropColumn("gateway_checked_at")
	})
}
