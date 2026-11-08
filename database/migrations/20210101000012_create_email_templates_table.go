package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000012CreateEmailTemplatesTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000012CreateEmailTemplatesTable) Signature() string {
	return "20210101000012_create_email_templates_table"
}

// Up Run the migrations.
func (r *M20210101000012CreateEmailTemplatesTable) Up() error {
	if err := facades.Schema().Create("email_templates", func(table schema.Blueprint) {
		table.ID("id")
		table.String("key")
		table.String("locale")
		table.String("subject")
		table.Text("body_html")
		table.Boolean("is_customized").Default(false)
		table.Timestamps()
		table.Unique("key", "locale")
	}); err != nil {
		return err
	}

	return nil
}

// Down Reverse the migrations.
func (r *M20210101000012CreateEmailTemplatesTable) Down() error {
	return facades.Schema().DropIfExists("email_templates")
}
