package support

import (
	"fmt"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
)

// DayCount is one bucket of a daily time series (dashboard charts).
type DayCount struct {
	Day   string `json:"day"`
	Count int64  `json:"count"`
}

// DailyCounts counts rows of table per day over the last `days` days
// (today included), one bucket per day, zero-filled. Both the lower bound and
// the bucket keys come from carbon (app.timezone), so the result never depends
// on the database session timezone.
//
// table, column and where are code constants — never pass request input.
// where may be empty; its placeholders are bound from args.
func DailyCounts(table, column, where string, days int, args ...any) []DayCount {
	start := carbon.Now().SubDays(days - 1).StartOfDay()

	// DATE() buckets by day on every engine; the cast makes the key scan as a
	// plain "YYYY-MM-DD" string wherever the connection runs.
	day := "DATE(" + column + ")"

	query := facades.Orm().Query().Table(table).
		Select(AsText(day)+" AS day", "count(*) AS count").
		Where(column+" >= ?", carbon.NewDateTime(start.Copy()))
	if where != "" {
		query = query.Where(where, args...)
	}

	var rows []DayCount
	// Group by the selected expression itself: MySQL's ONLY_FULL_GROUP_BY
	// rejects a select that only wraps the grouped one.
	if err := query.Group(AsText(day)).Get(&rows); err != nil {
		facades.Log().Error(fmt.Sprintf("daily counts %s: %v", table, err))
	}

	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		counts[row.Day] = row.Count
	}

	buckets := make([]DayCount, 0, days)
	for i := 0; i < days; i++ {
		// AddDays mutates the receiver: step from a copy each time.
		day := start.Copy().AddDays(i).ToDateString()
		buckets = append(buckets, DayCount{Day: day, Count: counts[day]})
	}

	return buckets
}
