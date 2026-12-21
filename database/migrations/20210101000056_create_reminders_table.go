package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000056CreateRemindersTable struct{}

func (*M20210101000056CreateRemindersTable) Signature() string {
	return "20210101000056_create_reminders_table"
}

// Up creates the Reminders app's scheduled messages.
func (*M20210101000056CreateRemindersTable) Up() error {
	return facades.Schema().Create("reminders", func(table schema.Blueprint) {
		table.ID()
		table.UnsignedBigInteger("team_id")
		table.UnsignedBigInteger("user_id").Nullable()
		table.String("title", 200)
		table.String("note", 1000).Nullable()
		// me (the author) or team (every member).
		table.String("audience", 10)
		// once, daily, weekly or monthly ("repeat" is reserved in MySQL).
		table.String("frequency", 10)
		// Repeats follow the wall clock of this zone across DST changes.
		table.String("timezone", 64)
		// The first occurrence; repeats count from it so the 31st stays the 31st.
		table.Timestamp("starts_at")
		// NULL once a one-off reminder went out or it was stopped.
		table.Timestamp("next_run_at").Nullable()
		table.Timestamp("last_sent_at").Nullable()
		table.Timestamps()
		table.Index("team_id", "next_run_at")
		table.Index("next_run_at")
		table.Foreign("team_id").References("id").On("teams").CascadeOnDelete()
		table.Foreign("user_id").References("id").On("users").NullOnDelete()
	})
}

func (*M20210101000056CreateRemindersTable) Down() error {
	return facades.Schema().DropIfExists("reminders")
}
