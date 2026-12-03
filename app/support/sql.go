package support

import (
	"strconv"
	"strings"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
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

// FormatTime renders a nullable timestamp with a carbon layout ("Y-m-d H:i"),
// or "" when unset — for JSON payloads that show a display string.
func FormatTime(at *carbon.DateTime, layout string) string {
	if at == nil {
		return ""
	}

	// pgx scans timestamptz in the process's local zone: show app.timezone.
	return at.Copy().SetTimezone(facades.Config().GetString("app.timezone")).Format(layout)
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
