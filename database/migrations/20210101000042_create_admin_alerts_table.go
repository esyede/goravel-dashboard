package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000042CreateAdminAlertsTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000042CreateAdminAlertsTable) Signature() string {
	return "20210101000042_create_admin_alerts_table"
}

// Up keeps what the watcher told the admins about, so each kind waits out
// its cooldown and the dashboard can show what is wrong; and the test job
// last sent to each queue, to tell a queue no worker drains.
func (r *M20210101000042CreateAdminAlertsTable) Up() error {
	if err := facades.Schema().Create("admin_alerts", func(table schema.Blueprint) {
		table.ID()
		table.String("kind", 30)
		table.UnsignedBigInteger("count").Default(0)
		table.Timestamp("created_at").Nullable()
		table.Index("kind", "created_at")
	}); err != nil {
		return err
	}

	return facades.Schema().Create("queue_heartbeats", func(table schema.Blueprint) {
		table.ID()
		table.String("connection", 60)
		table.String("queue", 100)
		table.Timestamp("sent_at").Nullable()
		table.Timestamp("seen_at").Nullable()
		table.Unique("connection", "queue")
	})
}

// Down Reverse the migrations.
func (r *M20210101000042CreateAdminAlertsTable) Down() error {
	if err := facades.Schema().DropIfExists("queue_heartbeats"); err != nil {
		return err
	}

	return facades.Schema().DropIfExists("admin_alerts")
}
