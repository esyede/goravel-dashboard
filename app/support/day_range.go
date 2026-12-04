package support

import (
	"time"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/support/carbon"
)

// DayRange is an inclusive YYYY-MM-DD range from the list filters' "from"
// and "to" query parameters; either side may be empty.
type DayRange struct {
	From string
	To   string
}

// ValidDay accepts YYYY-MM-DD only, empty otherwise.
func ValidDay(value string) string {
	if len(value) == 10 && carbon.Parse(value).IsValid() && carbon.Parse(value).ToDateString() == value {
		return value
	}

	return ""
}

// DayRangeFrom reads ?from=&to= from the request; invalid days are dropped
// and a reversed range is swapped.
func DayRangeFrom(ctx http.Context) DayRange {
	r := DayRange{From: ValidDay(ctx.Request().Query("from")), To: ValidDay(ctx.Request().Query("to"))}
	if r.From != "" && r.To != "" && r.From > r.To {
		r.From, r.To = r.To, r.From
	}

	return r
}

// Clauses filters column to the range: whole days of the display timezone,
// end exclusive, bound as UTC times. Times are bound, not strings: SQLite
// stores RFC3339 text ("…T…Z"), which never compares right against
// "YYYY-MM-DD HH:MM:SS".
func (r DayRange) Clauses(column string) ([]string, []any) {
	clauses, args := []string{}, []any{}
	if r.From != "" {
		clauses = append(clauses, column+" >= ?")
		args = append(args, dayStart(r.From, 0))
	}
	if r.To != "" {
		clauses = append(clauses, column+" < ?")
		args = append(args, dayStart(r.To, 1))
	}

	return clauses, args
}

// dayStart is the start of day (a valid YYYY-MM-DD) plus offset days in the
// display timezone, as the UTC time to bind (days are added on the local
// calendar: a DST day is 23 or 25 hours long).
func dayStart(day string, offset int) *carbon.DateTime {
	return StoredTime(carbon.ParseByLayout(day, time.DateOnly, DisplayZoneName()).AddDays(offset))
}
