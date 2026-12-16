package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000048TrackPendingGatewayPayment struct{}

const pendingPaymentLookup = "invoices_pending_payment_lookup"

func (*M20210101000048TrackPendingGatewayPayment) Signature() string {
	return "20210101000048_track_pending_gateway_payment"
}

func (*M20210101000048TrackPendingGatewayPayment) Up() error {
	return facades.Schema().Table("invoices", func(table schema.Blueprint) {
		table.String("pending_payment_gateway", 32).Nullable()
		table.String("pending_payment_channel", 64).Nullable()
		table.Index("status", "pending_payment_gateway", "gateway_checked_at").Name(pendingPaymentLookup)
	})
}

func (*M20210101000048TrackPendingGatewayPayment) Down() error {
	return facades.Schema().Table("invoices", func(table schema.Blueprint) {
		table.DropIndex(pendingPaymentLookup)
		table.DropColumn("pending_payment_channel", "pending_payment_gateway")
	})
}
