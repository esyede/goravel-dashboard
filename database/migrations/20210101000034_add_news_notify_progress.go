package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000034AddNewsNotifyProgress struct{}

// Signature The unique signature for the migration.
func (r *M20210101000034AddNewsNotifyProgress) Signature() string {
	return "20210101000034_add_news_notify_progress"
}

// Up lets news:notify commit an announcement a batch at a time: the lease
// marks the run working on the article (another run takes over once it
// lapses), the cursor the last member already notified.
func (r *M20210101000034AddNewsNotifyProgress) Up() error {
	return facades.Schema().Table("news", func(table schema.Blueprint) {
		table.UnsignedBigInteger("notify_cursor").Default(0)
		table.DateTimeTz("notify_lease_until").Nullable()
	})
}

// Down Reverse the migrations.
func (r *M20210101000034AddNewsNotifyProgress) Down() error {
	return facades.Schema().Table("news", func(table schema.Blueprint) {
		table.DropColumn("notify_cursor", "notify_lease_until")
	})
}
