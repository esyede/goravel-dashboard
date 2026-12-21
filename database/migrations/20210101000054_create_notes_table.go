package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000054CreateNotesTable struct{}

func (*M20210101000054CreateNotesTable) Signature() string {
	return "20210101000054_create_notes_table"
}

// Up creates the Notes app's notes; body is sanitized editor HTML.
func (*M20210101000054CreateNotesTable) Up() error {
	return facades.Schema().Create("notes", func(table schema.Blueprint) {
		table.ID()
		table.UnsignedBigInteger("team_id")
		table.UnsignedBigInteger("user_id").Nullable()
		table.String("title", 200)
		table.Text("body")
		table.Timestamp("pinned_at").Nullable()
		table.UnsignedBigInteger("updated_by").Nullable()
		table.Timestamps()
		table.Index("team_id", "pinned_at")
		table.Index("team_id", "updated_at")
		table.Foreign("team_id").References("id").On("teams").CascadeOnDelete()
		table.Foreign("user_id").References("id").On("users").NullOnDelete()
		table.Foreign("updated_by").References("id").On("users").NullOnDelete()
	})
}

func (*M20210101000054CreateNotesTable) Down() error {
	return facades.Schema().DropIfExists("notes")
}
