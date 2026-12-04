package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000036AddUserTimezone struct{}

// Signature The unique signature for the migration.
func (r *M20210101000036AddUserTimezone) Signature() string {
	return "20210101000036_add_user_timezone"
}

// Up stores a member's own display timezone (an IANA name); empty follows
// the app's display timezone. Times themselves stay UTC.
func (r *M20210101000036AddUserTimezone) Up() error {
	return facades.Schema().Table("users", func(table schema.Blueprint) {
		table.String("timezone", 64).Default("")
	})
}

// Down Reverse the migrations.
func (r *M20210101000036AddUserTimezone) Down() error {
	return facades.Schema().Table("users", func(table schema.Blueprint) {
		table.DropColumn("timezone")
	})
}
