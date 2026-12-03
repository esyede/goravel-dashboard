package services

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"golang.org/x/sync/singleflight"

	"goravel/app/support"
)

// Dashboard content cache (D22, D23): the active banners and the latest
// published news are read on every member dashboard but change rarely.
// Every admin write (create, update, delete) forgets the key, so the next
// request reads the new data; the news entry also expires when the next
// scheduled article goes live. Values are JSON, so any cache store works.
const (
	bannersCacheKey = "content.banners.active"
	bannersCacheTTL = 10 * time.Minute
	newsCacheKey    = "content.news.latest"
	newsCacheTTL    = 5 * time.Minute
)

// rememberJSON returns key's cached value decoded into out, or runs load,
// caches its result for ttl and decodes that.
func rememberJSON(key string, ttl time.Duration, load func() (any, error), out any) error {
	text, err := rememberRaw(key, ttl, load)
	if err != nil {
		return err
	}

	return json.Unmarshal([]byte(text), out)
}

// rememberRaw is rememberJSON without the decode: the cached JSON text.
func rememberRaw(key string, ttl time.Duration, load func() (any, error)) (string, error) {
	raw, err := facades.Cache().Remember(key, ttl, func() (any, error) {
		// Concurrent misses of one key share a single load (the cache
		// store has no stampede protection of its own).
		text, err, _ := rememberFlight.Do(key, func() (any, error) {
			value, err := load()
			if err != nil {
				return nil, err
			}
			encoded, err := json.Marshal(value)

			return string(encoded), err
		})

		return text, err
	})
	if err != nil {
		return "", err
	}
	text, _ := raw.(string)

	return text, nil
}

var rememberFlight singleflight.Group

// RememberJSON is rememberJSON for other packages.
func RememberJSON(key string, ttl time.Duration, load func() (any, error), out any) error {
	return rememberJSON(key, ttl, load, out)
}

// TeamSeries is the team dashboard's two 30-day charts.
type TeamSeries struct {
	Activity []support.DayCount `json:"activity"`
	Members  []support.DayCount `json:"members"`
}

// TeamDashboardSeries is the team dashboard's charts, cached a minute per
// team (two GROUP BY queries per dashboard view otherwise).
func TeamDashboardSeries(teamID uint) TeamSeries {
	var out TeamSeries
	key := fmt.Sprintf("team.series.%d.%s", teamID, carbon.Now().ToDateString())
	if err := rememberJSON(key, time.Minute, func() (any, error) {
		return TeamSeries{
			Activity: support.DailyCounts("activity_logs", "created_at", "team_id = ?", 30, teamID),
			Members:  support.DailyCounts("team_user", "created_at", "team_id = ?", 30, teamID),
		}, nil
	}, &out); err != nil {
		facades.Log().Error(fmt.Sprintf("team series: %v", err))
	}

	return out
}

// ForgetContentCache drops both entries (admin writes, tests).
func ForgetContentCache() {
	facades.Cache().Forget(bannersCacheKey)
	facades.Cache().Forget(newsCacheKey)
}
