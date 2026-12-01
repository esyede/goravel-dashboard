package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000023CreateNewsTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000023CreateNewsTable) Signature() string {
	return "20210101000023_create_news_table"
}

// Up creates news (admin announcements shown to members, D23) and news_reads
// (who opened which article: one row per reader, so views counts people,
// not page loads). published_at NULL is a draft; a future value is scheduled.
func (r *M20210101000023CreateNewsTable) Up() error {
	if err := facades.Schema().Create("news", func(table schema.Blueprint) {
		table.ID("id")
		table.String("title", 200)
		table.Text("body")
		table.Timestamp("published_at").Nullable()
		table.UnsignedInteger("views").Default(0)
		table.UnsignedBigInteger("created_by").Nullable()
		table.Timestamps()
		table.Index("published_at")
	}); err != nil {
		return err
	}

	return facades.Schema().Create("news_reads", func(table schema.Blueprint) {
		table.ID("id")
		table.UnsignedBigInteger("news_id")
		table.UnsignedBigInteger("user_id")
		table.Timestamp("created_at").Nullable()
		table.Foreign("news_id").References("id").On("news").CascadeOnDelete()
		table.Foreign("user_id").References("id").On("users").CascadeOnDelete()
		table.Unique("news_id", "user_id")
		table.Index("user_id")
	})
}

// Down Reverse the migrations.
func (r *M20210101000023CreateNewsTable) Down() error {
	if err := facades.Schema().DropIfExists("news_reads"); err != nil {
		return err
	}

	return facades.Schema().DropIfExists("news")
}
