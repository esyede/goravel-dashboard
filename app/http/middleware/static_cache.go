package middleware

import (
	"strings"

	"github.com/goravel/framework/contracts/http"
)

type staticCache struct {
}

// StaticCache lets browsers and CDNs keep versioned UI assets for a year:
// vendored files carry their version in the path (/ui/vendor/htmx-2.0.11…)
// and project files are linked with a content hash (views.AssetURL, ?v=…).
// Unversioned URLs are revalidated on every load.
func StaticCache() http.Middleware {
	return &staticCache{}
}

func (r *staticCache) Signature() string {
	return "static_cache"
}

func (r *staticCache) Handle(ctx http.Context) {
	path := ctx.Request().Path()
	if strings.HasPrefix(path, "/ui/") {
		if strings.HasPrefix(path, "/ui/vendor/") || ctx.Request().Query("v") != "" {
			ctx.Response().Header("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			ctx.Response().Header("Cache-Control", "no-cache")
		}
	}

	ctx.Request().Next()
}
