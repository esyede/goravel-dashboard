package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000016AddTotpLastStepColumns struct{}

// Signature The unique signature for the migration.
func (r *M20210101000016AddTotpLastStepColumns) Signature() string {
	return "20210101000016_add_totp_last_step_columns"
}

// Up stores the last accepted TOTP time step so a code works only once (I16).
func (r *M20210101000016AddTotpLastStepColumns) Up() error {
	for _, name := range []string{"users", "admins"} {
		if err := facades.Schema().Table(name, func(table schema.Blueprint) {
			table.BigInteger("totp_last_step").Default(0)
		}); err != nil {
			return err
		}
	}

	return nil
}

// Down Reverse the migrations.
func (r *M20210101000016AddTotpLastStepColumns) Down() error {
	for _, name := range []string{"users", "admins"} {
		if err := facades.Schema().Table(name, func(table schema.Blueprint) {
			table.DropColumn("totp_last_step")
		}); err != nil {
			return err
		}
	}

	return nil
}
