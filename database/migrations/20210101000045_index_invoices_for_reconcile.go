package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000045IndexInvoicesForReconcile struct{}

// Signature The unique signature for the migration.
func (r *M20210101000045IndexInvoicesForReconcile) Signature() string {
	return "20210101000045_index_invoices_for_reconcile"
}

// Up indexes what the reconcile run looks for every few minutes: open
// gateway payments not asked about lately.
func (r *M20210101000045IndexInvoicesForReconcile) Up() error {
	return facades.Schema().Table("invoices", func(table schema.Blueprint) {
		table.Index("gateway_status", "gateway_checked_at")
	})
}

// Down Reverse the migrations.
func (r *M20210101000045IndexInvoicesForReconcile) Down() error {
	return facades.Schema().Table("invoices", func(table schema.Blueprint) {
		table.DropIndex("gateway_status", "gateway_checked_at")
	})
}
