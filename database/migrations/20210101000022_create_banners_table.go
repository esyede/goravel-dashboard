package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000022CreateBannersTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000022CreateBannersTable) Signature() string {
	return "20210101000022_create_banners_table"
}

// Up creates banners: the slides of the member dashboard carousel (D22).
// Admins manage them; the image lives on disk (storage/app/banners) and the
// row keeps its file name. Lower sort_order shows first.
func (r *M20210101000022CreateBannersTable) Up() error {
	return facades.Schema().Create("banners", func(table schema.Blueprint) {
		table.ID("id")
		table.String("title", 150)
		table.String("link_url", 500).Nullable()
		table.String("image_file")
		table.String("image_mime", 50)
		table.Integer("sort_order").Default(0)
		table.Boolean("is_active").Default(true)
		table.Timestamps()
		table.Index("is_active", "sort_order")
	})
}

// Down Reverse the migrations.
func (r *M20210101000022CreateBannersTable) Down() error {
	return facades.Schema().DropIfExists("banners")
}
