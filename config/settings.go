package config

import (
	"github.com/goravel/framework/facades"
)

func init() {
	config := facades.Config()
	config.Add("settings", map[string]any{
		// Seconds the admin-editable settings (app name, maintenance, feature
		// switches…) stay in the cache store between requests. Saving them in
		// the panel clears the cache at once; other replicas sharing no cache
		// store (memory driver) pick the change up within this window.
		// 0 reads the database on every request.
		"cache_ttl": config.Env("SETTINGS_CACHE_TTL", 30),
	})
}
