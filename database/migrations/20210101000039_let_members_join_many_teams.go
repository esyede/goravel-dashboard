package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000039LetMembersJoinManyTeams struct{}

// Signature The unique signature for the migration.
func (r *M20210101000039LetMembersJoinManyTeams) Signature() string {
	return "20210101000039_let_members_join_many_teams"
}

// Up lets a member own and join several teams, once each. The new indexes
// come first, in their own statement: MySQL refuses to drop the unique index
// while the user_id foreign key has no other index to use.
func (r *M20210101000039LetMembersJoinManyTeams) Up() error {
	if err := facades.Schema().Table("team_user", func(table schema.Blueprint) {
		table.Index("user_id")
		table.Unique("team_id", "user_id")
	}); err != nil {
		return err
	}

	return facades.Schema().Table("team_user", func(table schema.Blueprint) {
		table.DropUnique("user_id")
	})
}

// Down restores one team per member; it fails while anyone is in two teams.
func (r *M20210101000039LetMembersJoinManyTeams) Down() error {
	if err := facades.Schema().Table("team_user", func(table schema.Blueprint) {
		table.Unique("user_id")
	}); err != nil {
		return err
	}

	return facades.Schema().Table("team_user", func(table schema.Blueprint) {
		table.DropUnique("team_id", "user_id")
		table.DropIndex("user_id")
	})
}
