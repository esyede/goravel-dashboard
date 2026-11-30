package middleware

import (
	"github.com/goravel/framework/contracts/http"

	"goravel/app/support"
)

type redirectIfAuthenticated struct {
}

// RedirectIfAuthenticated sends logged-in accounts away from guest-only pages (§4.3).
func RedirectIfAuthenticated() http.Middleware {
	return &redirectIfAuthenticated{}
}

func (r *redirectIfAuthenticated) Signature() string {
	return "redirect_if_authenticated"
}

func (r *redirectIfAuthenticated) Handle(ctx http.Context) {
	if _, ok := support.GuardID(ctx, support.UserGuard); ok {
		ctx.Response().Redirect(http.StatusFound, "/dashboard").Render()
		return
	}
	if _, ok := support.GuardID(ctx, support.AdminGuard); ok {
		ctx.Response().Redirect(http.StatusFound, "/admin/dashboard").Render()
		return
	}

	ctx.Request().Next()
}
