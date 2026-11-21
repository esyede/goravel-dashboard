package migrations

import (
	"github.com/goravel/framework/facades"
)

// M20210101000017DropEmailTemplatesTable removes the table behind the retired
// admin email-template editor. Mail now always renders the file templates in
// resources/views/mail/templates; fresh installs never create the table.
type M20210101000017DropEmailTemplatesTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000017DropEmailTemplatesTable) Signature() string {
	return "20210101000017_drop_email_templates_table"
}

// Up Run the migrations.
func (r *M20210101000017DropEmailTemplatesTable) Up() error {
	return facades.Schema().DropIfExists("email_templates")
}

// Down Reverse the migrations. The editor is gone, so nothing to restore.
func (r *M20210101000017DropEmailTemplatesTable) Down() error {
	return nil
}
