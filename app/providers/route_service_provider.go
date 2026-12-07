package providers

import (
	"io/fs"
	nethttp "net/http"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	limit "github.com/goravel/framework/http/limit"

	apphttp "goravel/app/http"
	"goravel/app/http/middleware"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/routes"
)

type RouteServiceProvider struct {
}

func (receiver *RouteServiceProvider) Register(app foundation.Application) {
}

func (receiver *RouteServiceProvider) Boot(app foundation.Application) {
	// Add HTTP middleware (ImpersonationAudit last: I10 write attribution).
	middlewares := append([]http.Middleware{middleware.Compress(), middleware.StaticCache()}, apphttp.Kernel{}.Middleware()...)
	middlewares = append(middlewares, middleware.VerifyCsrf(), middleware.HtmxRedirect(), middleware.MaintenanceMode(), middleware.ImpersonationAudit())
	facades.Route().GlobalMiddleware(middlewares...)

	receiver.configureRateLimiting()

	// Add routes
	routes.Web()
	routes.Admin()
	routes.Api()

	// UI assets (AdminLTE Lite, htmx, Alpine, app.js/css), embedded into the
	// binary. Must stay last: the fiber driver rebuilds its router on every
	// GlobalMiddleware() and Recover() call (routes.Web calls Recover),
	// silently dropping any route registered before that.
	if uiFS, err := fs.Sub(support.Assets, "public/ui"); err == nil {
		facades.Route().StaticFS("/ui", nethttp.FS(uiFS))
	}
}

func (receiver *RouteServiceProvider) configureRateLimiting() {
	// The member login (and the email change, which mails the new address):
	// the numbers come from Settings › System › Login protection
	// (services.LoginGuardSettings), read on every request.
	facades.RateLimiter().ForWithLimits("magic-link", func(ctx http.Context) []http.Limit {
		settings := services.NewSettingsService()
		// Same normalisation as the account lookup: " A@b.com" and
		// "a@b.com" share one bucket.
		email := strings.ToLower(strings.TrimSpace(ctx.Request().Input("email")))
		ip := support.ClientIP(ctx)
		// A bucket keeps the size it was made with, so the size is part of
		// its key: a changed setting starts fresh buckets at once instead
		// of after the old ones expire.
		sized := func(setting, bucket string) (int, string) {
			n := settings.Int(ctx, setting)
			return n, bucket + ":" + strconv.Itoa(n) + ":"
		}
		email10m, email10mKey := sized("login.limit_email_10m", "email")
		emailHour, emailHourKey := sized("login.limit_email_hour", "email-hour")
		emailDay, emailDayKey := sized("login.limit_email_day", "email-day")
		ip10m, ip10mKey := sized("login.limit_ip_10m", "ip")
		ipDay, ipDayKey := sized("login.limit_ip_day", "ip-day")

		return []http.Limit{
			limit.PerMinutes(10, email10m).By(email10mKey + email),
			limit.PerHour(emailHour).By(emailHourKey + email),
			limit.PerDay(emailDay).By(emailDayKey + email),
			limit.PerMinutes(10, ip10m).By(ip10mKey + ip),
			limit.PerDay(ipDay).By(ipDayKey + ip),
		}
	})

	// The admin login has its own buckets, so traffic on the member login
	// (open to anyone, for any address) never blocks an admin. The address
	// bucket is per IP: someone elsewhere cannot keep an admin's address
	// throttled; the hourly cap per address still stops mail flooding.
	facades.RateLimiter().ForWithLimits("admin-magic-link", func(ctx http.Context) []http.Limit {
		email := strings.ToLower(strings.TrimSpace(ctx.Request().Input("email")))
		ip := support.ClientIP(ctx)

		return []http.Limit{
			limit.PerMinutes(10, 5).By("email-ip:" + email + "|" + ip),
			limit.PerHour(30).By("email:" + email),
			limit.PerMinutes(10, 20).By("ip:" + ip),
		}
	})

	// 2FA enable/disable/recovery: codes are 6 digits, so guesses are
	// capped per session and per IP.
	facades.RateLimiter().ForWithLimits("two-factor", func(ctx http.Context) []http.Limit {
		limits := []http.Limit{limit.PerMinutes(10, 30).By("ip:" + support.ClientIP(ctx))}
		if session := ctx.Request().Session(); session != nil {
			limits = append(limits, limit.PerMinutes(10, 10).By("session:"+session.GetID()))
		}
		return limits
	})

	// The login challenge (/login/2fa, /login/2fa/passkey): the wrong-code
	// counter in the session can be raced with parallel requests and starts
	// over with every magic link, so guesses are also capped per account,
	// across sessions and links, for the hour and the day.
	facades.RateLimiter().ForWithLimits("two-factor-login", func(ctx http.Context) []http.Limit {
		limits := []http.Limit{limit.PerMinutes(10, 30).By("ip:" + support.ClientIP(ctx))}
		if accountType, id, ok := support.TwoFactorChallenge(ctx); ok {
			account := accountType + ":" + strconv.FormatUint(uint64(id), 10)
			limits = append(limits,
				limit.PerHour(10).By("account:"+account),
				limit.PerDay(20).By("account-day:"+account))
		}

		return limits
	})

	// "This wasn't me" links from the new-device email carry no email field,
	// so they get their own buckets: per IP, and per link (by its hash).
	facades.RateLimiter().ForWithLimits("device-revoke", func(ctx http.Context) []http.Limit {
		return []http.Limit{
			limit.PerMinutes(10, 30).By("ip:" + support.ClientIP(ctx)),
			limit.PerMinutes(10, 10).By("link:" + support.HashToken(ctx.Request().Route("token"))),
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
