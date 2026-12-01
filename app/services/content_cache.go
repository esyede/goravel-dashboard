package services

import (
	"encoding/json"
	"time"

	"github.com/goravel/framework/facades"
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
	raw, err := facades.Cache().Remember(key, ttl, func() (any, error) {
		value, err := load()
		if err != nil {
			return nil, err
		}
		encoded, err := json.Marshal(value)

		return string(encoded), err
	})
	if err != nil {
		return err
	}
	text, _ := raw.(string)

	return json.Unmarshal([]byte(text), out)
}

// ForgetContentCache drops both entries (admin writes, tests).
func ForgetContentCache() {
	facades.Cache().Forget(bannersCacheKey)
	facades.Cache().Forget(newsCacheKey)
}
