package middleware

import (
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
)

type securityHeaders struct {
	hsts bool
}

// SecurityHeaders sets the browser hardening headers on every response:
// no framing (clickjacking on the confirm modals), no MIME sniffing, no
// Referer leaking token URLs (/invitations/<token>, /devices/revoke/<token>)
// to other sites, and HSTS when the app is served over HTTPS.
func SecurityHeaders() http.Middleware {
	return &securityHeaders{hsts: strings.HasPrefix(facades.Config().GetString("app.url"), "https://")}
}

func (r *securityHeaders) Signature() string {
	return "security_headers"
}

func (r *securityHeaders) Handle(ctx http.Context) {
	response := ctx.Response()
	response.Header("X-Frame-Options", "DENY")
	response.Header("Content-Security-Policy", "frame-ancestors 'none'")
	response.Header("X-Content-Type-Options", "nosniff")
	response.Header("Referrer-Policy", "same-origin")
	if r.hsts {
		response.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}

	ctx.Request().Next()
}
