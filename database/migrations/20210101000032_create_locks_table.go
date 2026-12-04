package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000032CreateLocksTable struct{}

// Signature The unique signature for the migration.
func (r *M20210101000032CreateLocksTable) Signature() string {
	return "20210101000032_create_locks_table"
}

// Up creates locks: named locks shared by every instance (services.DBLock),
// for work that must not run twice at once even when each instance has its
// own memory cache (backups, restores).
func (r *M20210101000032CreateLocksTable) Up() error {
	return facades.Schema().Create("locks", func(table schema.Blueprint) {
		table.String("name", 100)
		table.String("owner", 64)
		table.DateTimeTz("expires_at")
		table.Primary("name")
	})
}

// Down Reverse the migrations.
func (r *M20210101000032CreateLocksTable) Down() error {
	return facades.Schema().DropIfExists("locks")
}
