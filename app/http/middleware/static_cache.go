package middleware

import (
	"strings"

	"github.com/goravel/framework/contracts/http"
)

// hashedAssetsPrefix holds Vite output whose file names carry a content hash
// (vite.config.js), so a URL's content never changes.
const hashedAssetsPrefix = "/build/assets/"

type staticCache struct {
}

// StaticCache lets browsers and CDNs keep hashed build assets for a year
// without revalidating; a new build ships new URLs.
func StaticCache() http.Middleware {
	return &staticCache{}
}

func (r *staticCache) Signature() string {
	return "static_cache"
}

func (r *staticCache) Handle(ctx http.Context) {
	if strings.HasPrefix(ctx.Request().Path(), hashedAssetsPrefix) {
		ctx.Response().Header("Cache-Control", "public, max-age=31536000, immutable")
	}

	ctx.Request().Next()
}
