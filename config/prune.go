package config

import (
	"github.com/goravel/framework/facades"
)

func init() {
	config := facades.Config()
	config.Add("prune", map[string]any{
		// Run `app:prune` from the in-process scheduler (daily, see app/console/kernel.go).
		"schedule": config.Env("PRUNE_SCHEDULE", "0 3 * * *"),

		// The retention windows are settings (Settings › System › Retention,
		// Settings › Features › Notifications); their PRUNE_* variables win.
	})
}
