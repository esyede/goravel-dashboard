package unit

import (
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"goravel/app/support"
	_ "goravel/tests" // boots the app on the test database
)

// MySQL and MariaDB share DB_CONNECTION=mysql but bound statements with
// different variables, and each rejects the other's.
func TestMySQLStatementTimeoutFollowsTheServer(t *testing.T) {
	assert.Equal(t, "max_execution_time=5000", support.MySQLStatementTimeout("8.4.13", 5000))
	assert.Equal(t, "max_execution_time=1500", support.MySQLStatementTimeout("8.0.40-0ubuntu0.24.04.1", 1500))
	assert.Equal(t, "max_statement_time=5", support.MySQLStatementTimeout("11.4.14-MariaDB-ubu2404", 5000))
	assert.Equal(t, "max_statement_time=1.5", support.MySQLStatementTimeout("10.11.6-MariaDB-log", 1500))
}

// On a MySQL or MariaDB test database: connections opened with the chosen
// parameter work and stop a statement that runs too long; the other
// server's variable refuses the connection (the bug this guards against).
func TestMySQLStatementTimeoutOnTheServer(t *testing.T) {
	config := facades.Config()
	if config.GetString("database.default") != "mysql" {
		t.Skip("MySQL/MariaDB only")
	}
	key := "database.connections.mysql."
	dsn := fmt.Sprintf("%s:%s@tcp(%s)/%s?charset=utf8mb4&parseTime=true&loc=%s",
		config.GetString(key+"username"), config.GetString(key+"password"),
		net.JoinHostPort(config.GetString(key+"host"), config.GetString(key+"port")),
		config.GetString(key+"database"), url.QueryEscape("UTC"))

	version, err := support.MySQLServerVersion(dsn, 5*time.Second)
	require.NoError(t, err)
	param := support.MySQLStatementTimeout(version, 1500)
	mariadb := strings.Contains(strings.ToLower(version), "mariadb")

	db, err := sql.Open("mysql", dsn+"&"+param)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)

	variable := "max_execution_time"
	if mariadb {
		variable = "max_statement_time"
	}
	var value float64
	require.NoError(t, db.QueryRow("SELECT @@SESSION."+variable).Scan(&value), version)
	if mariadb {
		assert.InDelta(t, 1.5, value, 0.001)
	} else {
		assert.InDelta(t, 1500, value, 0.001)
	}

	// A SELECT running past the bound is stopped (MySQL ends SLEEP early,
	// MariaDB fails the statement).
	start := time.Now()
	_ = db.QueryRow("SELECT SLEEP(4)").Scan(new(any))
	assert.Less(t, time.Since(start), 3*time.Second, version)

	// The other server's variable is unknown here: every connection fails.
	other := support.MySQLStatementTimeout("8.4.13", 1500)
	if !mariadb {
		other = support.MySQLStatementTimeout("11.4.14-MariaDB", 1500)
	}
	wrong, err := sql.Open("mysql", dsn+"&"+other)
	require.NoError(t, err)
	t.Cleanup(func() { _ = wrong.Close() })
	assert.ErrorContains(t, wrong.Ping(), "1193", version)
}
