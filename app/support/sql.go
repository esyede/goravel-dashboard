package support

import (
	"strconv"
	"strings"

	"github.com/goravel/framework/facades"
)

// AsText casts a column or expression to text on the configured connection.
// It is the only dialect-aware fragment the app needs (JSON document search and
// date bucketing must scan as strings everywhere); everything else goes through
// the ORM query builder.
func AsText(column string) string {
	// Ask the driver, not the connection name: a MySQL connection may be
	// registered under any name.
	if strings.EqualFold(facades.Orm().Query().Driver(), "mysql") {
		return "CAST(" + column + " AS CHAR)"
	}

	return "CAST(" + column + " AS TEXT)"
}

// LocalPath reports whether target is a path on this site, safe to redirect
// to: "//host" and "/\host" are other sites to a browser.
func LocalPath(target string) bool {
	return strings.HasPrefix(target, "/") && !strings.HasPrefix(target, "//") && !strings.HasPrefix(target, `/\`)
}

// EscapeLike neutralizes LIKE wildcards in user input; queries pair it with
// ESCAPE '!'.
func EscapeLike(value string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(value)
}

// FormatIDR renders an amount in rupiah: "Rp 150.000".
func FormatIDR(amount uint64) string {
	digits := strconv.FormatUint(amount, 10)
	var out strings.Builder
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out.WriteByte('.')
		}
		out.WriteRune(c)
	}

	return "Rp " + out.String()
}

// UniqueViolation reports whether err is a unique or primary key violation,
// on any supported database.
func UniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	text := err.Error()
	return strings.Contains(text, "UNIQUE constraint failed") || // SQLite
		strings.Contains(text, "SQLSTATE 23505") || strings.Contains(text, "duplicate key value") || // PostgreSQL
		strings.Contains(text, "Error 1062") || strings.Contains(text, "Duplicate entry") // MySQL, MariaDB
}
