package config

import (
	"github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/facades"
	redisfacades "github.com/goravel/redis/facades"

	"goravel/app/support"
)

// queueRetryAfter is how many seconds a job may stay reserved before the
// driver hands it out again: its worker died (SIGKILL, crash, a lost host).
// It must exceed the longest job, or a job still running is run twice. An
// attempt of a mail takes about a minute at most; retries are reserved anew.
const queueRetryAfter = 15 * 60

func init() {
	config := facades.Config()

	// Mail is queued by default so SMTP latency/outages never block a request;
	// tests stay synchronous and deterministic.
	defaultConnection := "database"
	if config.Env("APP_ENV", "production") == "testing" {
		defaultConnection = "sync"
	}

	config.Add("queue", map[string]any{
		// Default Queue Connection Name: "database" (worker runs inside the app
		// binary, see main.go) or "sync" (inline, no worker).
		"default": config.Env("QUEUE_CONNECTION", defaultConnection),

		// Queue Connections
		//
		// Here you may configure the connection information for each server that is used by your application.
		// Drivers: "sync", "database", "custom"
		"connections": map[string]any{
			"sync": map[string]any{
				"driver": "sync",
			},
			"database": map[string]any{
				// The framework's database driver with a working Pop.
				"driver":      "custom",
				"connection":  config.Env("DB_CONNECTION", "postgres"),
				"queue":       "default",
				"concurrent":  config.Env("QUEUE_CONCURRENCY", 2),
				"retry_after": queueRetryAfter,
				"via": func() (queue.Driver, error) {
					return support.QueueDatabase("database")
				},
			},
			"redis": map[string]any{
				"driver":      "custom",
				"connection":  "default",
				"queue":       "default",
				"concurrent":  config.Env("QUEUE_CONCURRENCY", 2),
				"retry_after": queueRetryAfter,
				"via": func() (queue.Driver, error) {
					return redisfacades.Queue("redis")
				},
			},
		},

		// Failed Queue Jobs
		//
		// These options configure the behavior of failed queue job logging so you
		// can control how and where failed jobs are stored.
		"failed": map[string]any{
			"database": config.Env("DB_CONNECTION", "postgres"),
			"table":    "failed_jobs",
		},
	})
}
