package config

import (
	"github.com/goravel/framework/facades"
)

func init() {
	config := facades.Config()

	// Production logs from info up; everything in development.
	defaultLevel := "debug"
	if config.Env("APP_ENV", "production") == "production" {
		defaultLevel = "info"
	}
	config.Add("logging", map[string]any{
		// Default Log Channel
		//
		// This option defines the default log channel that gets used when writing
		// messages to the logs. The name specified in this option should match
		// one of the channels defined in the "channels" configuration array.
		"default": config.Env("LOG_CHANNEL", "stack"),

		// Log Channels
		//
		// Here you may configure the log channels for your application.
		// Available Drivers: "single", "daily", "custom", "stack"
		// Available Level: "debug", "info", "warning", "error", "fatal", "panic"
		// LOG_REQUESTS=true logs one line per request (method, path, status,
		// duration, client IP, request id); see middleware.RequestID.
		"requests": config.Env("LOG_REQUESTS", false),

		"channels": map[string]any{
			"stack": map[string]any{
				"driver":   "stack",
				"channels": []string{"daily"},
			},
			"single": map[string]any{
				"driver": "single",
				"path":   "storage/logs/goravel.log",
				"level":  config.Env("LOG_LEVEL", defaultLevel),
				"print":  false,
			},
			"daily": map[string]any{
				"driver": "daily",
				"path":   "storage/logs/goravel.log",
				"level":  config.Env("LOG_LEVEL", defaultLevel),
				"days":   7,
				// LOG_STDOUT=true also writes every entry to stdout, where
				// containers and process managers collect logs.
				"print": config.Env("LOG_STDOUT", false),
			},
		},
	})
}
