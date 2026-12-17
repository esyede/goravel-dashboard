package middleware

import (
	"strings"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/support"
	"goravel/app/views"
)

type securityHeaders struct {
	hsts bool
	csp  string
}

// turnstileOrigin serves the Turnstile widget (script and its iframe).
const turnstileOrigin = "https://challenges.cloudflare.com"

// contentSecurityPolicy limits what a page may load and run. Scripts come
// from the app itself, the hashed theme boot and Turnstile only: an
// injected <script>, an inline handler or a script from another host does
// not run. 'unsafe-eval' stays because Alpine's standard build and htmx's
// hx-on evaluate the expressions written in attributes; styles stay
// inline-capable (style attributes and htmx's indicator style).
func contentSecurityPolicy() string {
	return strings.Join([]string{
		"default-src 'self'",
		"script-src 'self' " + strings.Join(views.InlineScriptHashes(), " ") + " 'unsafe-eval' " + turnstileOrigin,
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob: https://tripay.co.id",
		"font-src 'self' data:",
		"connect-src 'self'",
		"frame-src " + turnstileOrigin,
		"object-src 'none'",
		"base-uri 'self'",
		"frame-ancestors 'none'",
	}, "; ")
}

// SecurityHeaders sets the browser hardening headers on every response:
// a content security policy (see contentSecurityPolicy), no framing
// (clickjacking on the confirm modals), no MIME sniffing, no
// Referer leaking token URLs (/invitations/<token>, /devices/revoke/<token>)
// to other sites, and HSTS when the app is served over HTTPS.
func SecurityHeaders() http.Middleware {
	return &securityHeaders{hsts: support.ServesHTTPS(), csp: contentSecurityPolicy()}
}

func (r *securityHeaders) Signature() string {
	return "security_headers"
}

func (r *securityHeaders) Handle(ctx http.Context) {
	response := ctx.Response()
	response.Header("X-Frame-Options", "DENY")
	response.Header("Content-Security-Policy", r.csp)
	response.Header("X-Content-Type-Options", "nosniff")
	response.Header("Referrer-Policy", "same-origin")
	if r.hsts {
		response.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}

	ctx.Request().Next()
}
