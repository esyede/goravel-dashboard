package support

import (
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
)

// AsText casts a column or expression to text on the configured connection.
// It is the only dialect-aware fragment the app needs (JSON document search and
// date bucketing must scan as strings everywhere); everything else goes through
// the ORM query builder.
func AsText(column string) string {
	if facades.Config().GetString("database.default") == "mysql" {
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

	return at.Format(layout)
}
