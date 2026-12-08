package providers

import (
	"context"
	"io/fs"
	"path"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/facades"

	"goravel/app/support"
)

type AppServiceProvider struct {
}

func (receiver *AppServiceProvider) Register(app foundation.Application) {

}

func (receiver *AppServiceProvider) Boot(app foundation.Application) {
	preloadTranslations()
	warnProcessLocalCache()
}

// warnProcessLocalCache: the memory store lives in one process, so with
// more than one instance the rate limits, the backup lock and the
// scheduler's OnOneServer each count per instance. Fine on one server,
// wrong behind a load balancer; say so where production logs are read.
func warnProcessLocalCache() {
	if facades.Config().GetString("app.env") == "production" && facades.Config().GetString("cache.default") == "memory" {
		facades.Log().Warning("cache: CACHE_STORE=memory keeps rate limits, locks and OnOneServer per process; " +
			"use redis when running more than one instance")
	}
}

// preloadTranslations loads every lang/{locale}/{group}.json once at boot.
// The framework keeps loaded groups in one package-level map guarded only
// by a per-translator mutex, and facades.Lang builds a new translator per
// call: two requests loading a group at the same time could write that map
// concurrently (fatal "concurrent map writes"). With every group loaded
// before serving, requests only ever read it.
//
// Every Get first looks in the locale's JSON file (lang/{locale}.json) and
// the framework does not remember a file that is missing: without
// lang/en.json and lang/id.json each translated string cost a stat() on
// disk plus a lookup in the embedded files (a third of the CPU of a page
// under load). They hold {} and are loaded here like the groups.
func preloadTranslations() {
	locales, err := fs.ReadDir(support.Assets, "lang")
	if err != nil {
		return
	}
	for _, locale := range locales {
		if !locale.IsDir() {
			continue
		}
		groups, err := fs.ReadDir(support.Assets, path.Join("lang", locale.Name()))
		if err != nil {
			continue
		}
		lang := facades.Lang(context.Background())
		lang.SetLocale(locale.Name())
		_ = lang.Get("__preload") // lang/{locale}.json
		for _, group := range groups {
			if name, ok := strings.CutSuffix(group.Name(), ".json"); ok && !group.IsDir() {
				_ = lang.Get(name + ".__preload")
			}
		}
	}
}
