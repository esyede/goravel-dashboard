package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000027AddNewsFormat struct{}

// Signature The unique signature for the migration.
func (r *M20210101000027AddNewsFormat) Signature() string {
	return "20210101000027_add_news_format"
}

// Up adds news.format (D23): "text" (plain, blank line = paragraph; every
// article written before the editor) or "html" (from the rich-text editor,
// sanitized against an allowlist when saved and again when shown).
func (r *M20210101000027AddNewsFormat) Up() error {
	return facades.Schema().Table("news", func(table schema.Blueprint) {
		table.String("format", 10).Default("text")
	})
}

// Down Reverse the migrations.
func (r *M20210101000027AddNewsFormat) Down() error {
	return facades.Schema().Table("news", func(table schema.Blueprint) {
		table.DropColumn("format")
	})
}
