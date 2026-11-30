package middleware

import (
	"crypto/subtle"
	"net/url"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
)

// CsrfCookie is readable by scripts: Inertia copies it into X-XSRF-TOKEN.
const CsrfCookie = "XSRF-TOKEN"

type verifyCsrf struct {
}

// VerifyCsrf rejects state-changing requests (POST/PUT/PATCH/DELETE) that do
// not carry the session's CSRF token in X-CSRF-TOKEN (htmx), X-XSRF-TOKEN
// (Inertia, from the XSRF-TOKEN cookie) or the _token form field. Requests
// without a session — the Bearer API, /up and assets — are not checked.
// Session.Regenerate (login) rotates the token.
func VerifyCsrf() http.Middleware {
	return &verifyCsrf{}
}

func (r *verifyCsrf) Signature() string {
	return "verify_csrf"
}

func (r *verifyCsrf) Handle(ctx http.Context) {
	if !ctx.Request().HasSession() || !facades.Config().GetBool("http.csrf", true) {
		ctx.Request().Next()
		return
	}

	session := ctx.Request().Session()

	switch ctx.Request().Method() {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
	default:
		if !csrfTokenMatches(ctx, session.Token()) {
			ctx.Request().AbortWithStatusJson(http.StatusTokenMismatch, http.Json{"message": "CSRF token mismatch."})
			return
		}
	}

	ctx.Response().Cookie(http.Cookie{
		Name:     CsrfCookie,
		Value:    session.Token(),
		Path:     "/",
		MaxAge:   facades.Config().GetInt("session.lifetime", 120) * 60,
		Secure:   facades.Config().GetBool("session.secure"),
		SameSite: "Lax",
		HttpOnly: false,
	})
	ctx.Request().Next()
}

func csrfTokenMatches(ctx http.Context, expected string) bool {
	given := ctx.Request().Header("X-CSRF-TOKEN")
	if given == "" {
		if raw := ctx.Request().Header("X-XSRF-TOKEN"); raw != "" {
			given, _ = url.QueryUnescape(raw)
		}
	}
	if given == "" {
		given = ctx.Request().Input("_token")
	}

	return given != "" && expected != "" && subtle.ConstantTimeCompare([]byte(given), []byte(expected)) == 1
}
