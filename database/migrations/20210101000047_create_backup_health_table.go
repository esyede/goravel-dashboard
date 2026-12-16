package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000047CreateBackupHealthTable struct{}

func (*M20210101000047CreateBackupHealthTable) Signature() string {
	return "20210101000047_create_backup_health_table"
}

func (*M20210101000047CreateBackupHealthTable) Up() error {
	return facades.Schema().Create("backup_health", func(table schema.Blueprint) {
		table.BigIncrements("id")
		table.String("outcome", 16)
		table.BigInteger("success_at").Nullable()
		table.String("archive", 64).Nullable()
	})
}

func (*M20210101000047CreateBackupHealthTable) Down() error {
	return facades.Schema().DropIfExists("backup_health")
}
