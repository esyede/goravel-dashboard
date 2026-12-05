package support

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql" // registers "mysql"
)

// MySQLStatementTimeout is the DSN parameter that bounds how long the server
// runs one statement, for the server whose VERSION() is version: MySQL's
// max_execution_time (milliseconds, SELECT only) or MariaDB's
// max_statement_time (seconds, every statement). Each server rejects the
// other's variable (error 1193, unknown system variable), and the driver
// sets DSN parameters on every new connection, so the wrong one refuses all
// connections.
func MySQLStatementTimeout(version string, milliseconds int) string {
	if strings.Contains(strings.ToLower(version), "mariadb") {
		return "max_statement_time=" + strconv.FormatFloat(float64(milliseconds)/1000, 'f', -1, 64)
	}

	return fmt.Sprintf("max_execution_time=%d", milliseconds)
}

// MySQLServerVersion asks the server behind dsn for VERSION(), giving up
// after timeout.
func MySQLServerVersion(dsn string, timeout time.Duration) (string, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return "", err
	}
	defer func() { _ = db.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var version string
	err = db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&version)

	return version, err
}
