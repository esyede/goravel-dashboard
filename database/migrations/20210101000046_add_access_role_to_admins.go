package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000046AddAccessRoleToAdmins struct{}

func (*M20210101000046AddAccessRoleToAdmins) Signature() string {
	return "20210101000046_add_access_role_to_admins"
}

func (*M20210101000046AddAccessRoleToAdmins) Up() error {
	return facades.Schema().Table("admins", func(table schema.Blueprint) {
		table.String("access_role", 16).Default("platform")
	})
}

func (*M20210101000046AddAccessRoleToAdmins) Down() error {
	return facades.Schema().Table("admins", func(table schema.Blueprint) {
		table.DropColumn("access_role")
	})
}
