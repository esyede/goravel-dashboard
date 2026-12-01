package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000025CreateBillingTables struct{}

// Signature The unique signature for the migration.
func (r *M20210101000025CreateBillingTables) Signature() string {
	return "20210101000025_create_billing_tables"
}

// Up creates the billing module's tables (D25): plans (admin-managed,
// entitlements as JSON), one subscription row per team (its current plan
// and period; the row stays after it ends, remembering the used trial) and
// invoices (prices are copied in, so a later price change never touches an
// issued invoice; one gateway payment at a time per invoice, the gateway
// named — tripay, midtrans, …).
func (r *M20210101000025CreateBillingTables) Up() error {
	builder := facades.Schema()
	if err := builder.Create("plans", func(table schema.Blueprint) {
		table.ID("id")
		table.String("code", 50)
		table.String("name", 100)
		table.String("description", 500).Nullable()
		table.UnsignedBigInteger("price_monthly").Default(0) // IDR; 0 = not sold monthly
		table.UnsignedBigInteger("price_yearly").Default(0)  // IDR; 0 = not sold yearly
		table.Text("entitlements").Nullable()                // {"limits":{…},"allows":{…}}
		table.Integer("sort_order").Default(0)
		table.Boolean("is_active").Default(true)   // false = archived (not sold)
		table.Boolean("is_default").Default(false) // the plan of teams without a subscription
		table.Timestamps()
		table.Unique("code")
	}); err != nil {
		return err
	}

	if err := builder.Create("subscriptions", func(table schema.Blueprint) {
		table.ID("id")
		table.UnsignedBigInteger("team_id")
		table.UnsignedBigInteger("plan_id")
		table.String("period", 20) // monthly | yearly | trial
		table.Timestamp("starts_at").Nullable()
		table.Timestamp("ends_at").Nullable()
		table.Boolean("cancel_at_period_end").Default(false)
		table.UnsignedBigInteger("next_plan_id").Nullable() // downgrade at renewal
		table.String("next_period", 20).Nullable()
		table.Timestamp("canceled_at").Nullable() // ended by an admin
		table.Timestamp("trial_used_at").Nullable()
		table.Integer("reminder_stage").Default(0) // last "days left" reminder sent
		table.Timestamp("ended_notified_at").Nullable()
		table.Timestamps()
		table.Foreign("team_id").References("id").On("teams").CascadeOnDelete()
		table.Foreign("plan_id").References("id").On("plans")
		table.Unique("team_id")
		table.Index("ends_at")
	}); err != nil {
		return err
	}

	return builder.Create("invoices", func(table schema.Blueprint) {
		table.ID("id")
		table.String("number", 40)
		table.UnsignedBigInteger("team_id")
		table.UnsignedBigInteger("plan_id")
		table.String("plan_name", 100)
		table.String("period", 20)
		table.String("kind", 20)   // new | renewal
		table.String("status", 20) // unpaid | paid | expired | canceled
		table.UnsignedBigInteger("amount")
		table.Timestamp("due_at").Nullable()
		table.Timestamp("paid_at").Nullable()
		table.UnsignedBigInteger("created_by").Nullable()
		// The current gateway payment (none until a channel is chosen).
		table.Integer("attempts").Default(0)
		table.String("gateway", 30).Nullable()
		table.String("gateway_reference", 100).Nullable()
		table.String("gateway_merchant_ref", 60).Nullable()
		table.String("gateway_status", 20).Nullable()
		table.String("payment_method", 40).Nullable()
		table.String("payment_name", 100).Nullable()
		table.String("pay_code", 100).Nullable()
		table.String("checkout_url", 500).Nullable()
		table.String("qr_url", 500).Nullable()
		table.UnsignedBigInteger("fee_customer").Default(0)
		table.UnsignedBigInteger("total_amount").Default(0)
		table.Text("instructions").Nullable()
		table.Timestamp("transaction_expires_at").Nullable()
		table.Timestamps()
		table.Foreign("team_id").References("id").On("teams").CascadeOnDelete()
		table.Unique("number")
		table.Unique("gateway", "gateway_reference")
		table.Index("team_id", "status")
		table.Index("status", "due_at")
	})
}

// Down Reverse the migrations.
func (r *M20210101000025CreateBillingTables) Down() error {
	for _, name := range []string{"invoices", "subscriptions", "plans"} {
		if err := facades.Schema().DropIfExists(name); err != nil {
			return err
		}
	}

	return nil
}
