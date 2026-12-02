package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/facades"
)

type M20210101000028AddActivityTeamIndexes struct{}

// Signature The unique signature for the migration.
func (r *M20210101000028AddActivityTeamIndexes) Signature() string {
	return "20210101000028_add_activity_team_indexes"
}

// Up replaces the single team_id index on activity_logs with the two the
// team pages use: the newest rows of a team (ORDER BY id DESC) and the
// team's daily series (created_at range).
func (r *M20210101000028AddActivityTeamIndexes) Up() error {
	return facades.Schema().Table("activity_logs", func(table schema.Blueprint) {
		table.Index("team_id", "id")
		table.Index("team_id", "created_at")
		table.DropIndex("team_id")
	})
}

// Down restores the single team_id index.
func (r *M20210101000028AddActivityTeamIndexes) Down() error {
	return facades.Schema().Table("activity_logs", func(table schema.Blueprint) {
		table.Index("team_id")
		table.DropIndex("team_id", "created_at")
		table.DropIndex("team_id", "id")
	})
}
