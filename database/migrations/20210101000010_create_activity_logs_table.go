package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000010CreateActivityLogsTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000010CreateActivityLogsTable) Signature() string {
	return "20210101000010_create_activity_logs_table"
}

// Up Run the migrations.
func (r *M20210101000010CreateActivityLogsTable) Up() error {
	return facades.Schema().Create("activity_logs", func(table schema.Blueprint) {
		table.ID("id")
		table.String("actor_type")
		table.UnsignedBigInteger("actor_id").Nullable()
		table.UnsignedBigInteger("team_id").Nullable()
		table.String("action")
		table.String("subject_type").Nullable()
		table.UnsignedBigInteger("subject_id").Nullable()
		table.Jsonb("properties").Nullable()
		table.String("ip").Default("")
		table.String("user_agent").Default("")
		table.Timestamp("created_at")
		table.Index("actor_type", "actor_id")
		table.Index("action")
		table.Index("team_id")
		table.Index("created_at")
	})
}

// Down Reverse the migrations.
func (r *M20210101000010CreateActivityLogsTable) Down() error {
	return facades.Schema().DropIfExists("activity_logs")
}
