package support

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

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
// (today included), one bucket per day, zero-filled. The days are those of
// loc (the reader's display timezone); their boundaries are bound to the query as UTC
// times, so no engine
// buckets by its own idea of a day: SQLite's DATE() would turn a stored
// "+07:00" time into UTC first, and Postgres/MySQL follow the session zone.
//
// The closed days (before today) are counted once and cached until
// midnight; each call then counts today only, a short range on the index.
// A row deleted or back-dated into a closed day shows from the next day.
//
// table, column and where are code constants — never pass request input.
// where may be empty; its placeholders are bound from args.
func DailyCounts(loc *time.Location, table, column, where string, days int, args ...any) []DayCount {
	today := InZone(loc, nil).StartOfDay()
	start := today.Copy().SubDays(days - 1)

	closed, cached := []int64{}, false
	key := seriesCacheKey(table, column, where, days, today.ToDateString(), loc, args)
	if raw, ok := facades.Cache().Get(key).(string); ok {
		cached = json.Unmarshal([]byte(raw), &closed) == nil && len(closed) == days-1
	}
	if !cached {
		var err error
		if closed, err = countDays(table, column, where, start, days-1, args); err == nil {
			if encoded, err := json.Marshal(closed); err == nil {
				// Until a little past midnight: the key carries the date, so a
				// stale entry is never read, only left to expire.
				_ = facades.Cache().Put(key, string(encoded), time.Until(today.Copy().AddDay().StdTime())+time.Minute)
			}
		}
	}
	current, _ := countDays(table, column, where, today, 1, args)

	buckets := make([]DayCount, 0, days)
	for i := 0; i < days; i++ {
		count := int64(0)
		if i < len(closed) {
			count = closed[i]
		}
		if i == days-1 && len(current) == 1 {
			count = current[0]
		}
		// AddDays mutates the receiver: step from a copy each time.
		buckets = append(buckets, DayCount{Day: start.Copy().AddDays(i).ToDateString(), Count: count})
	}

	return buckets
}

// countDays counts rows per day for n days from start, in one query over
// [start, start+n days). Zeros (and the error) when the query fails.
func countDays(table, column, where string, start *carbon.Carbon, n int, args []any) ([]int64, error) {
	if n <= 0 {
		return []int64{}, nil
	}
	// Times are bound, not strings (see DayRange.Clauses).
	bound := func(day int) *carbon.DateTime { return StoredTime(start.Copy().AddDays(day)) }

	selects := make([]string, 0, n)
	bounds := make([]any, 0, 2*n)
	for i := 0; i < n; i++ {
		// COUNT, not SUM: an integer on every engine (MySQL sums to DECIMAL).
		selects = append(selects, fmt.Sprintf("COUNT(CASE WHEN %s >= ? AND %s < ? THEN 1 END) AS d%d", column, column, i))
		bounds = append(bounds, bound(i), bound(i+1))
	}

	query := facades.Orm().Query().Table(table).
		SelectRaw(strings.Join(selects, ", "), bounds...).
		Where(column+" >= ?", bound(0)).Where(column+" < ?", bound(n))
	if where != "" {
		query = query.Where(where, args...)
	}

	row := map[string]any{}
	counts := make([]int64, n)
	if err := query.Scan(&row); err != nil {
		facades.Log().Error(fmt.Sprintf("daily counts %s: %v", table, err))
		return counts, err
	}
	for i := range counts {
		counts[i] = countValue(row["d"+strconv.Itoa(i)])
	}

	return counts, nil
}

// seriesCacheKey names one series' closed days on one date.
func seriesCacheKey(table, column, where string, days int, date string, loc *time.Location, args []any) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s|%s|%s|%d|%v|%s", table, column, where, days, args, loc.String()))

	return "series." + date + "." + hex.EncodeToString(sum[:12])
}

func countValue(value any) int64 {
	if raw, ok := value.([]byte); ok {
		value = string(raw)
	}

	return cast.ToInt64(value)
}
