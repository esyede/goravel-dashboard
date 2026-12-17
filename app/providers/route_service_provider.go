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
	// Member login and email change keep their existing buckets. Requests
	// from registration have their own buckets, with the same settings.
	facades.RateLimiter().ForWithLimits("magic-link", mailFormLimits("magic-link", ""))
	facades.RateLimiter().ForWithLimits("signup", mailFormLimits("signup", "signup:"))

	// The admin login has its own buckets, so traffic on the member login
	// (open to anyone, for any address) never blocks an admin. The address
	// bucket is per IP: someone elsewhere cannot keep an admin's address
	// throttled; the hourly cap per address still stops mail flooding.
	facades.RateLimiter().ForWithLimits("admin-magic-link", func(ctx http.Context) []http.Limit {
		email := strings.ToLower(strings.TrimSpace(ctx.Request().Input("email")))
		ip := support.ClientIP(ctx)
		emailIP, emailIPKey := sizedBucket(ctx, "login.admin_email_ip_10m", "email-ip")
		emailHour, emailHourKey := sizedBucket(ctx, "login.admin_email_hour", "email")
		ip10m, ip10mKey := sizedBucket(ctx, "login.admin_ip_10m", "ip")

		return []http.Limit{
			limit.PerMinutes(10, emailIP).By(emailIPKey + email + "|" + ip).Response(throttled("admin-magic-link", "email-ip")),
			limit.PerHour(emailHour).By(emailHourKey + email).Response(throttled("admin-magic-link", "email")),
			limit.PerMinutes(10, ip10m).By(ip10mKey + ip).Response(throttled("admin-magic-link", "ip")),
		}
	})

	// 2FA enable/disable/recovery: codes are 6 digits, so guesses are
	// capped per session and per IP.
	facades.RateLimiter().ForWithLimits("two-factor", func(ctx http.Context) []http.Limit {
		limits := []http.Limit{limit.PerMinutes(10, 30).By("ip:" + support.ClientIP(ctx)).Response(throttled("two-factor", "ip"))}
		if session := ctx.Request().Session(); session != nil {
			limits = append(limits, limit.PerMinutes(10, 10).By("session:"+session.GetID()).Response(throttled("two-factor", "session")))
		}
		return limits
	})

	// The login challenge (/login/2fa, /login/2fa/passkey): the wrong-code
	// counter in the session can be raced with parallel requests and starts
	// over with every magic link, so guesses are also capped per account,
	// across sessions and links, for the hour and the day.
	facades.RateLimiter().ForWithLimits("two-factor-login", func(ctx http.Context) []http.Limit {
		limits := []http.Limit{limit.PerMinutes(10, 30).By("ip:" + support.ClientIP(ctx)).Response(throttled("two-factor-login", "ip"))}
		if accountType, id, ok := support.TwoFactorChallenge(ctx); ok {
			account := accountType + ":" + strconv.FormatUint(uint64(id), 10)
			hour, hourKey := sizedBucket(ctx, "login.two_factor_account_hour", "account")
			day, dayKey := sizedBucket(ctx, "login.two_factor_account_day", "account-day")
			limits = append(limits,
				limit.PerHour(hour).By(hourKey+account).Response(throttled("two-factor-login", "account")),
				limit.PerDay(day).By(dayKey+account).Response(throttled("two-factor-login", "account-day")))
		}

		return limits
	})

	// "This wasn't me" links from the new-device email carry no email field,
	// so they get their own buckets: per IP, and per link (by its hash).
	facades.RateLimiter().ForWithLimits("device-revoke", func(ctx http.Context) []http.Limit {
		return []http.Limit{
			limit.PerMinutes(10, 30).By("ip:" + support.ClientIP(ctx)).Response(throttled("device-revoke", "ip")),
			limit.PerMinutes(10, 10).By("link:" + support.HashToken(ctx.Request().Route("token"))).Response(throttled("device-revoke", "link")),
		}
	})

	// Starting a trial, a checkout or a payment calls the gateway, so each is
	// capped per member and per team.
	facades.RateLimiter().ForWithLimits("billing", func(ctx http.Context) []http.Limit {
		limits := []http.Limit{limit.PerMinutes(10, 20).By("team:" + ctx.Request().Route("team")).Response(throttled("billing", "team"))}
		if user := support.User(ctx); user != nil {
			limits = append(limits, limit.PerMinutes(10, 10).By("user:"+strconv.FormatUint(uint64(user.ID), 10)).Response(throttled("billing", "user")))
		}
		return limits
	})

	// Payment callbacks, per IP: anyone can post one, and each is recorded.
	// A gateway retries a refused callback, so a burst is not lost.
	facades.RateLimiter().ForWithLimits("webhooks", func(ctx http.Context) []http.Limit {
		return []http.Limit{limit.PerMinute(240).By("ip:" + support.ClientIP(ctx)).Response(throttled("webhooks", "ip"))}
	})

	// The MCP endpoint, per IP, before a token is looked at.
	facades.RateLimiter().ForWithLimits("mcp", func(ctx http.Context) []http.Limit {
		return []http.Limit{limit.PerMinute(300).By("ip:" + support.ClientIP(ctx)).Response(throttled("mcp", "ip"))}
	})

	// api.rate_per_minute requests / minute / token (60 by default, §4.7);
	// the key is a hash, never the raw secret.
	facades.RateLimiter().ForWithLimits("api", func(ctx http.Context) []http.Limit {
		raw := strings.TrimSpace(strings.TrimPrefix(ctx.Request().Header("Authorization"), "Bearer "))
		perMinute, key := sizedBucket(ctx, "api.rate_per_minute", "token")
		return []http.Limit{
			limit.PerMinutes(1, perMinute).By(key + support.HashToken(raw)).Response(apiRateLimited),
		}
	})
}

func mailFormLimits(limiter, prefix string) func(http.Context) []http.Limit {
	return func(ctx http.Context) []http.Limit {
		// Same normalisation as the account lookup: " A@b.com" and
		// "a@b.com" share one bucket.
		email := strings.ToLower(strings.TrimSpace(ctx.Request().Input("email")))
		ip := support.ClientIP(ctx)
		email10m, email10mKey := sizedBucket(ctx, "login.limit_email_10m", prefix+"email")
		emailHour, emailHourKey := sizedBucket(ctx, "login.limit_email_hour", prefix+"email-hour")
		emailDay, emailDayKey := sizedBucket(ctx, "login.limit_email_day", prefix+"email-day")
		ip10m, ip10mKey := sizedBucket(ctx, "login.limit_ip_10m", prefix+"ip")
		ipDay, ipDayKey := sizedBucket(ctx, "login.limit_ip_day", prefix+"ip-day")

		return []http.Limit{
			limit.PerMinutes(10, email10m).By(email10mKey + email).Response(throttled(limiter, "email")),
			limit.PerHour(emailHour).By(emailHourKey + email).Response(throttled(limiter, prefix+"email-hour")),
			limit.PerDay(emailDay).By(emailDayKey + email).Response(throttled(limiter, prefix+"email-day")),
			limit.PerMinutes(10, ip10m).By(ip10mKey + ip).Response(throttled(limiter, prefix+"ip")),
			limit.PerDay(ipDay).By(ipDayKey + ip).Response(throttled(limiter, prefix+"ip-day")),
		}
	}
}

// sizedBucket reads a bucket size from a setting and returns it with the
// bucket's key prefix. A bucket keeps the size it was made with, so the size
// is part of its key: a changed setting starts fresh buckets at once instead
// of after the old ones expire.
func sizedBucket(ctx http.Context, setting, bucket string) (int, string) {
	n := max(services.NewSettingsService().Int(ctx, setting), 1)
	return n, bucket + ":" + strconv.Itoa(n) + ":"
}

// throttled answers a throttled request with the throttle's plain 429 and
// logs the hit (support.SecurityWarning: never an activity row, never the
// address or the token behind the bucket).
func throttled(limiter, bucket string) func(http.Context) {
	return func(ctx http.Context) {
		support.SecurityWarning(ctx, "rate_limited", limiter+":"+bucket)
		ctx.Request().Abort(http.StatusTooManyRequests)
	}
}

// apiRateLimited answers a throttled API call in the API's error envelope
// (docs/api.md); the throttle has already set Retry-After and the
// X-RateLimit headers.
func apiRateLimited(ctx http.Context) {
	support.SecurityWarning(ctx, "rate_limited", "api:token")
	ctx.Response().Json(http.StatusTooManyRequests, support.APIErrorBody(
		"rate_limited", facades.Lang(ctx).Get("api.errors.rate_limited"), nil,
	)).Abort()
}
