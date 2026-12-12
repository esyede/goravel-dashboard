package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000043CreateMailLogsTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000043CreateMailLogsTable) Signature() string {
	return "20210101000043_create_mail_logs_table"
}

// Up keeps every mail the app sends and what became of it, so "the mail
// never came" has an answer. The body is not kept: it holds sign-in links.
func (r *M20210101000043CreateMailLogsTable) Up() error {
	return facades.Schema().Create("mail_logs", func(table schema.Blueprint) {
		table.ID()
		table.String("template", 60)
		table.String("recipient", 255)
		table.String("subject", 255)
		table.String("status", 20)
		table.UnsignedInteger("attempts").Default(0)
		table.String("error", 500).Nullable()
		table.Timestamp("sent_at").Nullable()
		table.Timestamps()
		table.Index("recipient")
		table.Index("created_at")
	})
}

// Down Reverse the migrations.
func (r *M20210101000043CreateMailLogsTable) Down() error {
	return facades.Schema().DropIfExists("mail_logs")
}
