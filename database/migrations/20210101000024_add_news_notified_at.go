package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000024AddNewsNotifiedAt struct{}

// Signature The unique signature for the migration.
func (r *M20210101000024AddNewsNotifiedAt) Signature() string {
	return "20210101000024_add_news_notified_at"
}

// Up adds news.notified_at: when members were notified of the article
// (D23). Articles already published count as notified, so deploying this
// does not announce old news.
func (r *M20210101000024AddNewsNotifiedAt) Up() error {
	if err := facades.Schema().Table("news", func(table schema.Blueprint) {
		table.Timestamp("notified_at").Nullable()
	}); err != nil {
		return err
	}
	// Through the schema (the migration's own connection/transaction): a
	// separate ORM connection would wait on the ALTER's lock forever.
	return facades.Schema().Sql("UPDATE news SET notified_at = published_at WHERE published_at IS NOT NULL AND published_at <= CURRENT_TIMESTAMP")
}

// Down Reverse the migrations.
func (r *M20210101000024AddNewsNotifiedAt) Down() error {
	return facades.Schema().Table("news", func(table schema.Blueprint) {
		table.DropColumn("notified_at")
	})
}
