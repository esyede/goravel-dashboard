package config

import (
	"github.com/goravel/framework/contracts/database/driver"
	"github.com/goravel/framework/facades"
	mysqlfacades "github.com/goravel/mysql/facades"
	postgresfacades "github.com/goravel/postgres/facades"
	sqlitefacades "github.com/goravel/sqlite/facades"
)

func init() {
	config := facades.Config()
	config.Add("database", map[string]any{
		// Default database connection name
		"default": config.Env("DB_CONNECTION", "postgres"),

		// Database connections
		"connections": map[string]any{
			"postgres": map[string]any{
				"host":     config.Env("DB_HOST", "127.0.0.1"),
				"port":     config.Env("DB_PORT", 5432),
				"database": config.Env("DB_DATABASE", "forge"),
				"username": config.Env("DB_USERNAME", "forge"),
				"password": config.Env("DB_PASSWORD", ""),
				"prefix":   "",
				"singular": false,
				"via": func() (driver.Driver, error) {
					return postgresfacades.Postgres("postgres")
				},
			},
			"sqlite": map[string]any{
				"database": config.Env("DB_DATABASE", "forge"),
				// URI DSN so per-connection pragmas apply to every pooled
				// connection: foreign keys are enforced (ON DELETE CASCADE
				// parity with Postgres/MySQL) and the busy timeout stays on.
				// WAL lets readers run while a write is in progress (device
				// touches, activity logs) instead of queueing behind it.
				// Transactions start IMMEDIATE (SQLite ignores FOR UPDATE):
				// read-then-write transactions queue on the write lock (busy
				// timeout) instead of failing with SQLITE_BUSY at the write.
				"dsn":      "file:" + config.EnvString("DB_DATABASE", "forge") + "?_txlock=immediate&_pragma=busy_timeout(60000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)",
				"prefix":   "",
				"singular": false,
				"via": func() (driver.Driver, error) {
					return sqlitefacades.Sqlite("sqlite")
				},
			},
			"mysql": map[string]any{
				"host":     config.Env("DB_HOST", "127.0.0.1"),
				"port":     config.Env("DB_PORT", 3306),
				"database": config.Env("DB_DATABASE", "forge"),
				"username": config.Env("DB_USERNAME", "forge"),
				"password": config.Env("DB_PASSWORD", ""),
				"charset":  "utf8mb4", // empty charset makes the driver send SET charset='' (SQL error)
				"prefix":   "",
				"singular": false,
				"via": func() (driver.Driver, error) {
					return mysqlfacades.Mysql("mysql")
				},
			},
		},

		// Pool configuration
		"pool": map[string]any{
			// Sets the maximum number of connections in the idle
			// connection pool.
			//
			// If MaxOpenConns is greater than 0 but less than the new MaxIdleConns,
			// then the new MaxIdleConns will be reduced to match the MaxOpenConns limit.
			//
			// If n <= 0, no idle connections are retained.
			// Kept equal to max_open_conns so a busy app reuses connections
			// instead of opening and closing them under load.
			"max_idle_conns": config.Env("DB_MAX_IDLE_CONNS", 50),
			// Sets the maximum number of open connections to the database.
			//
			// If MaxIdleConns is greater than 0 and the new MaxOpenConns is less than
			// MaxIdleConns, then MaxIdleConns will be reduced to match the new
			// MaxOpenConns limit.
			//
			// If n <= 0, then there is no limit on the number of open connections.
			"max_open_conns": config.Env("DB_MAX_OPEN_CONNS", 50),
			// Sets the maximum amount of time a connection may be idle.
			//
			// Expired connections may be closed lazily before reuse.
			//
			// If d <= 0, connections are not closed due to a connection's idle time.
			// Unit: Second
			"conn_max_idletime": config.Env("DB_CONN_MAX_IDLETIME", 300),
			// Sets the maximum amount of time a connection may be reused.
			//
			// Expired connections may be closed lazily before reuse.
			//
			// If d <= 0, connections are not closed due to a connection's age.
			// Unit: Second
			"conn_max_lifetime": 3600,
		},

		// Sets the threshold for slow queries in milliseconds, the slow query will be logged.
		// Unit: Millisecond
		"slow_threshold": 200,

		// Redis connections (CACHE_STORE / SESSION_DRIVER / QUEUE_CONNECTION=redis).
		"redis": map[string]any{
			"default": map[string]any{
				"host":     config.Env("REDIS_HOST", "127.0.0.1"),
				"password": config.Env("REDIS_PASSWORD", ""),
				"port":     config.Env("REDIS_PORT", 6379),
				"database": config.Env("REDIS_DB", 0),
			},
		},

		// Migration Repository Table
		//
		// This table keeps track of all the migrations that have already run for
		// your application. Using this information, we can determine which of
		// the migrations on disk haven't actually been run in the database.
		"migrations": map[string]any{
			"table": "migrations",
		},
	})
}
