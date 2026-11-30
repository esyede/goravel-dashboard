package middleware

import (
	"crypto/subtle"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
)

type verifyCsrf struct {
}

// VerifyCsrf rejects state-changing requests (POST/PUT/PATCH/DELETE) that do
// not carry the session's CSRF token in X-CSRF-TOKEN (htmx, from
// <meta name="csrf-token">) or the _token form field (plain forms). Requests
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

	switch ctx.Request().Method() {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
	default:
		if !csrfTokenMatches(ctx, ctx.Request().Session().Token()) {
			ctx.Request().AbortWithStatusJson(http.StatusTokenMismatch, http.Json{"message": "CSRF token mismatch."})
			return
		}
	}

	ctx.Request().Next()
}

func csrfTokenMatches(ctx http.Context, expected string) bool {
	given := ctx.Request().Header("X-CSRF-TOKEN")
	if given == "" {
		given = ctx.Request().Input("_token")
	}

	return given != "" && expected != "" && subtle.ConstantTimeCompare([]byte(given), []byte(expected)) == 1
}
