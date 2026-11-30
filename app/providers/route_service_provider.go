package providers

import (
	"io/fs"
	nethttp "net/http"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	limit "github.com/goravel/framework/http/limit"

	apphttp "goravel/app/http"
	"goravel/app/http/middleware"
	"goravel/app/support"
	"goravel/routes"
)

type RouteServiceProvider struct {
}

func (receiver *RouteServiceProvider) Register(app foundation.Application) {
}

func (receiver *RouteServiceProvider) Boot(app foundation.Application) {
	// Add HTTP middleware (ImpersonationAudit last: I10 write attribution).
	middlewares := append([]http.Middleware{middleware.StaticCache()}, apphttp.Kernel{}.Middleware()...)
	middlewares = append(middlewares, middleware.VerifyCsrf(), middleware.InertiaRedirect(), middleware.HtmxRedirect(), middleware.MaintenanceMode(), middleware.ImpersonationAudit())
	facades.Route().GlobalMiddleware(middlewares...)

	receiver.configureRateLimiting()

	// Add routes
	routes.Web()
	routes.Admin()
	routes.Api()

	// Built assets (npm run build), embedded into the binary. Must stay last:
	// the fiber driver rebuilds its router on every GlobalMiddleware() and
	// Recover() call (routes.Web calls Recover), silently dropping any route
	// registered before that.
	if buildFS, err := fs.Sub(support.Assets, "public/build"); err == nil {
		facades.Route().StaticFS("/build", nethttp.FS(buildFS))
	}
	// Go-only UI prototype assets (Tailwind output, vendored htmx/Alpine, font).
	if uiFS, err := fs.Sub(support.Assets, "public/ui"); err == nil {
		facades.Route().StaticFS("/ui", nethttp.FS(uiFS))
	}
}

func (receiver *RouteServiceProvider) configureRateLimiting() {
	facades.RateLimiter().ForWithLimits("magic-link", func(ctx http.Context) []http.Limit {
		return []http.Limit{
			limit.PerMinutes(10, 5).By("email:" + strings.ToLower(ctx.Request().Input("email"))),
			limit.PerMinutes(10, 20).By("ip:" + ctx.Request().Ip()),
		}
	})

	// 60 requests / minute / token (§4.7); the key is a hash, never the raw secret.
	facades.RateLimiter().ForWithLimits("api", func(ctx http.Context) []http.Limit {
		raw := strings.TrimSpace(strings.TrimPrefix(ctx.Request().Header("Authorization"), "Bearer "))
		return []http.Limit{
			limit.PerMinutes(1, 60).By("token:" + support.HashToken(raw)),
		}
	})
}
