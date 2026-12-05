// Package testdb gives each test package its own database. It is imported
// (blank) by goravel/tests only, so it never reaches the server binary.
//
// It must act before goravel/config reads DB_DATABASE and builds the DSNs in
// its init. The Go spec (1.21+) initializes, at each step, the first package
// in import-path order whose imports are ready: this package imports only the
// standard library and drivers, and "goravel/bootstrap/testdb" sorts before
// "goravel/config", so it always runs first. goravel/tests checks the result
// after boot (Database) and fails loudly if that ever changes.
package testdb

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib" // registers "pgx"
)

// Database is the database this test binary was given ("" when the
// environment did not ask for one); goravel/tests checks that the app uses it.
var Database string

func init() {
	isolatePackageDatabase()
}

// isolatePackageDatabase gives each test package its own database, so
// `go test ./...` runs the packages side by side instead of one at a time
// (-p 1) on a shared one: DB_DATABASE gets the package's name appended
// (goravel_test_feature, goravel_test_unit; for SQLite before the file's
// extension), and a MySQL/MariaDB or Postgres database is created when it is
// missing. It reads the environment only: with
// APP_ENV=testing, DB_CONNECTION and DB_DATABASE set there (qa.sh, CI).
// Anything else, such as a database named in .env, is used as it is.
func isolatePackageDatabase() {
	if os.Getenv("APP_ENV") != "testing" {
		return
	}
	connection, name := os.Getenv("DB_CONNECTION"), os.Getenv("DB_DATABASE")
	pkg, ok := strings.CutSuffix(filepath.Base(os.Args[0]), ".test") // go test names binaries <package>.test
	if connection == "" || name == "" || !ok || pkg == "" {
		return
	}

	switch connection {
	case "sqlite":
		ext := filepath.Ext(name)
		name = strings.TrimSuffix(name, ext) + "_" + pkg + ext
	case "mysql", "postgres":
		name = name + "_" + pkg
	default:
		return
	}
	// goravel/tests.RequireTestDatabase checks the name again once the app
	// has booted; nothing is created for a name it would refuse.
	if !strings.Contains(strings.ToLower(name), "test") {
		return
	}
	if err := os.Setenv("DB_DATABASE", name); err != nil {
		panic(err)
	}
	Database = name
	if connection != "sqlite" {
		if err := createDatabase(connection, name); err != nil {
			// The connection made at boot reports a missing database; a
			// database that exists works even if this could not run.
			fmt.Fprintf(os.Stderr, "tests: could not create database %s: %v\n", name, err)
		}
	}
}

// createDatabase creates the named database on the server the environment
// points at, unless it exists. Port and user default like qa.sh.
func createDatabase(connection, name string) error {
	host := envOr("DB_HOST", "127.0.0.1")
	password := os.Getenv("DB_PASSWORD")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if connection == "mysql" {
		cfg := mysql.NewConfig()
		cfg.User = envOr("DB_USERNAME", "root")
		cfg.Passwd = password
		cfg.Net = "tcp"
		cfg.Addr = net.JoinHostPort(host, envOr("DB_PORT", "3306"))
		db, err := sql.Open("mysql", cfg.FormatDSN())
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		_, err = db.ExecContext(ctx, "CREATE DATABASE IF NOT EXISTS `"+strings.ReplaceAll(name, "`", "``")+
			"` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci")

		return err
	}

	dsn := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(envOr("DB_USERNAME", "postgres"), password),
		Host:   net.JoinHostPort(host, envOr("DB_PORT", "5432")),
		Path:   "/postgres",
	}
	if sslmode := os.Getenv("DB_SSLMODE"); sslmode != "" {
		dsn.RawQuery = url.Values{"sslmode": {sslmode}}.Encode()
	}
	db, err := sql.Open("pgx", dsn.String())
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	_, err = db.ExecContext(ctx, `CREATE DATABASE "`+strings.ReplaceAll(name, `"`, `""`)+`"`)

	return err
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}
