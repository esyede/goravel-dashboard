package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000029AddUsersTrialUsedAt struct{}

// Signature The unique signature for the migration.
func (r *M20210101000029AddUsersTrialUsedAt) Signature() string {
	return "20210101000029_add_users_trial_used_at"
}

// Up records the trial on the owner as well as on the team: deleting the
// team and creating a new one no longer yields a second trial. Owners whose
// team already used its trial are backfilled.
func (r *M20210101000029AddUsersTrialUsedAt) Up() error {
	if err := facades.Schema().Table("users", func(table schema.Blueprint) {
		table.Timestamp("trial_used_at").Nullable()
	}); err != nil {
		return err
	}

	return facades.Schema().Sql(`UPDATE users SET trial_used_at = (
		SELECT MAX(s.trial_used_at) FROM subscriptions s JOIN teams t ON t.id = s.team_id
		WHERE t.owner_id = users.id AND s.trial_used_at IS NOT NULL
	) WHERE EXISTS (
		SELECT 1 FROM subscriptions s JOIN teams t ON t.id = s.team_id
		WHERE t.owner_id = users.id AND s.trial_used_at IS NOT NULL
	)`)
}

// Down Reverse the migrations.
func (r *M20210101000029AddUsersTrialUsedAt) Down() error {
	return facades.Schema().Table("users", func(table schema.Blueprint) {
		table.DropColumn("trial_used_at")
	})
}
