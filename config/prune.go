package config

import (
	"github.com/goravel/framework/facades"
)

func init() {
	config := facades.Config()
	config.Add("prune", map[string]any{
		// Run `app:prune` from the in-process scheduler (daily, see app/console/kernel.go).
		"schedule": config.Env("PRUNE_SCHEDULE", "0 3 * * *"),

		// Used or expired magic-link / email-change tokens are deleted this many
		// hours after they expire.
		"token_grace_hours": config.Env("PRUNE_TOKEN_GRACE_HOURS", 24),

		// Read notifications older than this are deleted (0 = keep forever).
		"notifications_days": config.Env("PRUNE_NOTIFICATIONS_DAYS", 90),

		// Failed queue jobs older than this are deleted (0 = keep forever).
		"failed_jobs_days": config.Env("PRUNE_FAILED_JOBS_DAYS", 30),

		// Activity log (audit trail) rows older than this are deleted
		// (0 = keep forever — the default, it is an audit trail).
		"activity_logs_days": config.Env("PRUNE_ACTIVITY_LOGS_DAYS", 0),
	})
}
