package middleware

import (
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	frameworkmiddleware "github.com/goravel/framework/http/middleware"
)

type verifyCsrf struct {
	inner http.Middleware
}

// VerifyCsrf runs Goravel's VerifyCsrfToken (X-CSRF-TOKEN header from
// <meta name="csrf-token"> for htmx, or the _token form field; 419 otherwise)
// on session requests only. Requests without a session — the Bearer API, /up
// and assets — are not checked, and http.csrf switches it off for test suites.
// Session.Regenerate (login) rotates the token.
func VerifyCsrf() http.Middleware {
	return &verifyCsrf{inner: frameworkmiddleware.VerifyCsrfToken()}
}

func (r *verifyCsrf) Signature() string {
	return "verify_csrf"
}

func (r *verifyCsrf) Handle(ctx http.Context) {
	if !ctx.Request().HasSession() || !facades.Config().GetBool("http.csrf", true) {
		ctx.Request().Next()
		return
	}

	r.inner.Handle(ctx)
}
