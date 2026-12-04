package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000035AddSubscriptionUpdatedIndex struct{}

// Signature The unique signature for the migration.
func (r *M20210101000035AddSubscriptionUpdatedIndex) Signature() string {
	return "20210101000035_add_subscription_updated_index"
}

// Up indexes the admin subscriptions list's order (newest change first),
// so a page is read off the index instead of sorting every subscription.
func (r *M20210101000035AddSubscriptionUpdatedIndex) Up() error {
	return facades.Schema().Table("subscriptions", func(table schema.Blueprint) {
		table.Index("updated_at")
	})
}

// Down Reverse the migrations.
func (r *M20210101000035AddSubscriptionUpdatedIndex) Down() error {
	return facades.Schema().Table("subscriptions", func(table schema.Blueprint) {
		table.DropIndex("updated_at")
	})
}
