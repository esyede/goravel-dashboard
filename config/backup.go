package config

import (
	"github.com/goravel/framework/facades"
)

func init() {
	config := facades.Config()
	config.Add("backup", map[string]any{
		// Run `app:backup` from the in-process scheduler while the "backup"
		// feature is on (see app/console/kernel.go). The disk and how many
		// archives to keep are set in Admin → Settings → Features → Backup.
		"schedule":      config.Env("BACKUP_SCHEDULE", "30 2 * * *"),
		"max_age_hours": config.Env("BACKUP_MAX_AGE_HOURS", 30),
	})
}
