package support

import (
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

// Clauses filters column to the range (whole UTC days, end exclusive). Times
// are bound, not strings: SQLite stores RFC3339 text ("…T…Z"), which never
// compares right against "YYYY-MM-DD HH:MM:SS".
func (r DayRange) Clauses(column string) ([]string, []any) {
	clauses, args := []string{}, []any{}
	if r.From != "" {
		clauses = append(clauses, column+" >= ?")
		args = append(args, carbon.NewDateTime(carbon.Parse(r.From).StartOfDay()))
	}
	if r.To != "" {
		clauses = append(clauses, column+" < ?")
		args = append(args, carbon.NewDateTime(carbon.Parse(r.To).AddDay().StartOfDay()))
	}

	return clauses, args
}

// Contains reports whether day (YYYY-MM-DD) falls in the range; an empty
// day only matches an unset range.
func (r DayRange) Contains(day string) bool {
	if r.From == "" && r.To == "" {
		return true
	}
	if day == "" {
		return false
	}

	return (r.From == "" || day >= r.From) && (r.To == "" || day <= r.To)
}
