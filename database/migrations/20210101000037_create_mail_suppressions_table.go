package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000037CreateMailSuppressionsTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000037CreateMailSuppressionsTable) Signature() string {
	return "20210101000037_create_mail_suppressions_table"
}

// Up creates mail_suppressions: addresses the mail server refused for good
// (no such mailbox). No more mail goes there, so a flood of links to bad
// addresses cannot pile up bounces against the sender's reputation.
func (r *M20210101000037CreateMailSuppressionsTable) Up() error {
	return facades.Schema().Create("mail_suppressions", func(table schema.Blueprint) {
		table.ID("id")
		table.String("email")
		table.String("reason", 255).Default("")
		table.Timestamp("created_at")
		table.Unique("email")
	})
}

// Down Reverse the migrations.
func (r *M20210101000037CreateMailSuppressionsTable) Down() error {
	return facades.Schema().DropIfExists("mail_suppressions")
}
