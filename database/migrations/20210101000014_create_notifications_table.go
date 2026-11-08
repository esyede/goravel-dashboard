package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000014CreateNotificationsTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000014CreateNotificationsTable) Signature() string {
	return "20210101000014_create_notifications_table"
}

// Up Run the migrations.
func (r *M20210101000014CreateNotificationsTable) Up() error {
	return facades.Schema().Create("notifications", func(table schema.Blueprint) {
		table.ID("id")
		table.UnsignedBigInteger("user_id")
		table.String("type")
		table.String("title")
		table.Text("body")
		table.Jsonb("data").Nullable()
		table.Timestamp("read_at").Nullable()
		table.Timestamp("created_at")
		table.Foreign("user_id").References("id").On("users").CascadeOnDelete()
		table.Index("user_id", "read_at")
		table.Index("created_at")
	})
}

// Down Reverse the migrations.
func (r *M20210101000014CreateNotificationsTable) Down() error {
	return facades.Schema().DropIfExists("notifications")
}
