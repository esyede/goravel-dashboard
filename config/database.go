package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/goravel/framework/contracts/database/driver"
	"github.com/goravel/framework/facades"
	mysqlfacades "github.com/goravel/mysql/facades"
	postgresfacades "github.com/goravel/postgres/facades"
	sqlitefacades "github.com/goravel/sqlite/facades"

	"goravel/app/support"
)

func init() {
	config := facades.Config()
	config.Add("database", map[string]any{
		// Default database connection name
		"default": config.Env("DB_CONNECTION", "mysql"),

		// Database connections
		"connections": map[string]any{
			"postgres": map[string]any{
				"host":     config.Env("DB_HOST", "127.0.0.1"),
				"port":     config.Env("DB_PORT", 5432),
				"database": config.Env("DB_DATABASE", "forge"),
				"username": config.Env("DB_USERNAME", "forge"),
				"password": config.Env("DB_PASSWORD", ""),
				// Built here instead of by the driver: credentials are
				// URL-escaped (a password with @ or / broke the driver's DSN)
				// and the session timeouts below are added.
				"dsn":      postgresDSN(),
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
				"dsn":      mysqlDSN(),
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
			// Half of max_open_conns: a busy app reuses connections instead of
			// opening and closing them, an idle one gives them back.
			"max_idle_conns": config.Env("DB_MAX_IDLE_CONNS", 10),
			// Sets the maximum number of open connections to the database.
			//
			// If MaxIdleConns is greater than 0 and the new MaxOpenConns is less than
			// MaxIdleConns, then MaxIdleConns will be reduced to match the new
			// MaxOpenConns limit.
			//
			// If n <= 0, then there is no limit on the number of open connections.
			// 20 per instance: two web instances, a worker and CLI commands
			// stay well under Postgres' default max_connections (100).
			"max_open_conns": config.Env("DB_MAX_OPEN_CONNS", 20),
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

// statementTimeout is DB_STATEMENT_TIMEOUT in milliseconds for the server
// process; 0 (the default) leaves statements unbounded. Commands (artisan
// migrate, app:backup, app:restore …) never get it: an index build or a
// table dump may rightly run for minutes. Note the scheduler runs backups
// inside the server process too: set this only when a full read of the
// largest table (activity_logs) stays well within it.
func statementTimeout() int {
	if slices.Contains(os.Args[1:], "artisan") {
		return 0
	}

	seconds, _ := strconv.Atoi(facades.Config().EnvString("DB_STATEMENT_TIMEOUT", "0"))

	return max(seconds, 0) * 1000
}

// postgresDSN: the driver's own parameters (sslmode when set, the app
// timezone, the public schema) plus idle_in_transaction_session_timeout,
// which ends a session left idle inside a transaction (a leaked transaction
// holding row locks) after a minute, and the optional statement_timeout.
func postgresDSN() string {
	config := facades.Config()
	if config.EnvString("DB_HOST", "127.0.0.1") == "" {
		return ""
	}
	query := url.Values{}
	if sslmode := config.EnvString("DB_SSLMODE", ""); sslmode != "" {
		query.Set("sslmode", sslmode)
	}
	query.Set("timezone", config.GetString("app.timezone", "UTC"))
	query.Set("search_path", config.EnvString("DB_SCHEMA", "public"))
	query.Set("idle_in_transaction_session_timeout", "60000")
	if timeout := statementTimeout(); timeout > 0 {
		query.Set("statement_timeout", fmt.Sprint(timeout))
	}
	dsn := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(config.EnvString("DB_USERNAME", "forge"), config.EnvString("DB_PASSWORD", "")),
		Host:     net.JoinHostPort(config.EnvString("DB_HOST", "127.0.0.1"), config.EnvString("DB_PORT", "5432")),
		Path:     "/" + config.EnvString("DB_DATABASE", "forge"),
		RawQuery: query.Encode(),
	}

	return dsn.String()
}

// mysqlDSN is the driver's own DSN while no statement timeout is set; with
// one, the server's own bound is added: max_execution_time (ms, SELECT only)
// on MySQL, max_statement_time (seconds, every statement) on MariaDB. Both
// use DB_CONNECTION=mysql, so the server is asked which it is, once at boot;
// when it cannot be reached the timeout is left off with a warning (the
// wrong variable would refuse every connection, even after it comes up).
func mysqlDSN() string {
	config := facades.Config()
	timeout := statementTimeout()
	// Built for every connection's map; only the one in use may ask its
	// server (another engine's port would hold the boot up to the timeout).
	if timeout == 0 || config.EnvString("DB_CONNECTION", "mysql") != "mysql" {
		return ""
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s)/%s?charset=utf8mb4&parseTime=true&loc=%s&multiStatements=true",
		config.EnvString("DB_USERNAME", "forge"), config.EnvString("DB_PASSWORD", ""),
		net.JoinHostPort(config.EnvString("DB_HOST", "127.0.0.1"), config.EnvString("DB_PORT", "3306")),
		config.EnvString("DB_DATABASE", "forge"), url.QueryEscape(config.GetString("app.timezone", "UTC")))
	version, err := support.MySQLServerVersion(dsn, 5*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: DB_STATEMENT_TIMEOUT left off: cannot ask the database server its version: %v\n", err)
		return ""
	}

	return dsn + "&" + support.MySQLStatementTimeout(version, timeout)
}
