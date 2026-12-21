package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000055CreateTasksTable struct{}

func (*M20210101000055CreateTasksTable) Signature() string {
	return "20210101000055_create_tasks_table"
}

// Up creates the Tasks app's to-dos. due_on is the calendar day as
// YYYY-MM-DD text: a DATE written from Go lands in SQLite as a full
// timestamp, and "due on or before today" must compare the same on every
// engine.
func (*M20210101000055CreateTasksTable) Up() error {
	return facades.Schema().Create("tasks", func(table schema.Blueprint) {
		table.ID()
		table.UnsignedBigInteger("team_id")
		table.String("title", 200)
		table.Text("description").Nullable()
		table.String("priority", 10).Default("normal")
		table.UnsignedBigInteger("assignee_id").Nullable()
		table.UnsignedBigInteger("created_by").Nullable()
		table.String("due_on", 10).Nullable()
		// When the assignee was told the task is due (NULL = not yet).
		table.Timestamp("due_notified_at").Nullable()
		table.Timestamp("completed_at").Nullable()
		table.UnsignedBigInteger("completed_by").Nullable()
		table.Timestamps()
		table.Index("team_id", "completed_at")
		table.Index("due_on", "due_notified_at")
		table.Index("assignee_id")
		table.Foreign("team_id").References("id").On("teams").CascadeOnDelete()
		table.Foreign("assignee_id").References("id").On("users").NullOnDelete()
		table.Foreign("created_by").References("id").On("users").NullOnDelete()
		table.Foreign("completed_by").References("id").On("users").NullOnDelete()
	})
}

func (*M20210101000055CreateTasksTable) Down() error {
	return facades.Schema().DropIfExists("tasks")
}
