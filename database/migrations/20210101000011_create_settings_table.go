package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000011CreateSettingsTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000011CreateSettingsTable) Signature() string {
	return "20210101000011_create_settings_table"
}

// Up Run the migrations.
func (r *M20210101000011CreateSettingsTable) Up() error {
	return facades.Schema().Create("settings", func(table schema.Blueprint) {
		table.ID("id")
		table.String("key")
		table.Jsonb("value").Nullable()
		table.String("group").Default("")
		table.Timestamps()
		table.Unique("key")
	})
}

// Down Reverse the migrations.
func (r *M20210101000011CreateSettingsTable) Down() error {
	return facades.Schema().DropIfExists("settings")
}
