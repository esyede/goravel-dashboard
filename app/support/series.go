package support

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/spf13/cast"
)

// DayCount is one bucket of a daily time series (dashboard charts).
type DayCount struct {
	Day   string `json:"day"`
	Count int64  `json:"count"`
}

// DailyCounts counts rows of table per day over the last `days` days
// (today included), one bucket per day, zero-filled. The day boundaries come
// from carbon (app.timezone) and are compared in the query, so no engine
// buckets by its own idea of a day: SQLite's DATE() would turn a stored
// "+07:00" time into UTC first, and Postgres/MySQL follow the session zone.
//
// table, column and where are code constants — never pass request input.
// where may be empty; its placeholders are bound from args.
func DailyCounts(table, column, where string, days int, args ...any) []DayCount {
	start := carbon.Now().SubDays(days - 1).StartOfDay()

	// Times are bound, not strings (see DayRange.Clauses).
	bound := func(day int) *carbon.DateTime { return carbon.NewDateTime(start.Copy().AddDays(day)) }

	selects := make([]string, 0, days)
	bounds := make([]any, 0, 2*days)
	for i := 0; i < days; i++ {
		// COUNT, not SUM: an integer on every engine (MySQL sums to DECIMAL).
		selects = append(selects, fmt.Sprintf("COUNT(CASE WHEN %s >= ? AND %s < ? THEN 1 END) AS d%d", column, column, i))
		bounds = append(bounds, bound(i), bound(i+1))
	}

	query := facades.Orm().Query().Table(table).
		SelectRaw(strings.Join(selects, ", "), bounds...).
		Where(column+" >= ?", bound(0))
	if where != "" {
		query = query.Where(where, args...)
	}

	row := map[string]any{}
	if err := query.Scan(&row); err != nil {
		facades.Log().Error(fmt.Sprintf("daily counts %s: %v", table, err))
	}

	buckets := make([]DayCount, 0, days)
	for i := 0; i < days; i++ {
		// AddDays mutates the receiver: step from a copy each time.
		buckets = append(buckets, DayCount{Day: start.Copy().AddDays(i).ToDateString(), Count: countValue(row["d"+strconv.Itoa(i)])})
	}

	return buckets
}

func countValue(value any) int64 {
	if raw, ok := value.([]byte); ok {
		value = string(raw)
	}

	return cast.ToInt64(value)
}
