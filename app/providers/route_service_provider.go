package providers

import (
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
	middlewares := apphttp.Kernel{}.Middleware()
	middlewares = append(middlewares, middleware.MaintenanceMode(), middleware.ImpersonationAudit())
	facades.Route().GlobalMiddleware(middlewares...)

	receiver.configureRateLimiting()

	// Add routes
	routes.Web()
	routes.Admin()
	routes.Api()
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
