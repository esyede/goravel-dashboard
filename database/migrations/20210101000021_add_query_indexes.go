package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000021AddQueryIndexes struct{}

// Signature The unique signature for the migration.
func (r *M20210101000021AddQueryIndexes) Signature() string {
	return "20210101000021_add_query_indexes"
}

// Up adds the indexes the queries actually filter and join on (measured on
// 100k users / 30k teams / 500k audit rows: the admin dashboard's top teams
// went from ~58 s to milliseconds once team_user.team_id was indexed).
func (r *M20210101000021AddQueryIndexes) Up() error {
	builder := facades.Schema()
	steps := []struct {
		table string
		fn    func(schema.Blueprint)
	}{
		// members of a team, seat counts, per-team member counts
		{"team_user", func(t schema.Blueprint) { t.Index("team_id") }},
		// pending invites per team; invitations of an email (accept, export, delete)
		{"team_invitations", func(t schema.Blueprint) { t.Index("team_id"); t.Index("email") }},
		// signup charts and joined/last-login filters
		{"users", func(t schema.Blueprint) { t.Index("created_at"); t.Index("last_login_at") }},
		// owner lookups (delete guard, owner search) and created filters
		{"teams", func(t schema.Blueprint) { t.Index("owner_id"); t.Index("created_at") }},
		// "activity about this user" on the admin user page; sign-in series
		{"activity_logs", func(t schema.Blueprint) { t.Index("subject_type", "subject_id"); t.Index("action", "created_at") }},
		// a user's newest submission (their KYC status) — replaces (user_id);
		// added first: MySQL keeps an index its foreign key needs
		{"kyc_submissions", func(t schema.Blueprint) { t.Index("user_id", "id"); t.DropIndex("user_id") }},
		// newest notifications of a user (bell, inbox)
		{"notifications", func(t schema.Blueprint) { t.Index("user_id", "id") }},
	}
	for _, step := range steps {
		if err := builder.Table(step.table, step.fn); err != nil {
			return err
		}
	}

	return nil
}

// Down drops them again.
func (r *M20210101000021AddQueryIndexes) Down() error {
	builder := facades.Schema()
	steps := []struct {
		table string
		fn    func(schema.Blueprint)
	}{
		{"team_user", func(t schema.Blueprint) { t.DropIndex("team_id") }},
		{"team_invitations", func(t schema.Blueprint) { t.DropIndex("team_id"); t.DropIndex("email") }},
		{"users", func(t schema.Blueprint) { t.DropIndex("created_at"); t.DropIndex("last_login_at") }},
		{"teams", func(t schema.Blueprint) { t.DropIndex("owner_id"); t.DropIndex("created_at") }},
		{"activity_logs", func(t schema.Blueprint) {
			t.DropIndex("subject_type", "subject_id")
			t.DropIndex("action", "created_at")
		}},
		{"kyc_submissions", func(t schema.Blueprint) { t.Index("user_id"); t.DropIndex("user_id", "id") }},
		{"notifications", func(t schema.Blueprint) { t.DropIndex("user_id", "id") }},
	}
	for _, step := range steps {
		if err := builder.Table(step.table, step.fn); err != nil {
			return err
		}
	}

	return nil
}
