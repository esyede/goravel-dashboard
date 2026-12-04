package middleware

import (
	"github.com/goravel/framework/contracts/http"

	"goravel/app/support"
)

type notImpersonating struct {
	redirect string
	message  string
}

// NotImpersonating refuses a route while an admin views as the user: the
// user's own sign-in factors (2FA, recovery codes, passkeys), API tokens
// (which outlive the impersonation and act as the user) and the account
// itself are theirs to change, never the admin's (I10). An empty redirect
// goes back to the page at the request's own path.
func NotImpersonating(redirect, message string) http.Middleware {
	return &notImpersonating{redirect: redirect, message: message}
}

func (r *notImpersonating) Signature() string {
	return "not_impersonating"
}

func (r *notImpersonating) Handle(ctx http.Context) {
	if session := ctx.Request().Session(); session != nil && session.Get(support.ImpersonatorKey) != nil {
		support.FlashError(ctx, r.message)
		redirect := r.redirect
		if redirect == "" {
			redirect = ctx.Request().Path()
		}
		ctx.Response().Redirect(http.StatusFound, redirect).Render()
		return
	}

	ctx.Request().Next()
}
