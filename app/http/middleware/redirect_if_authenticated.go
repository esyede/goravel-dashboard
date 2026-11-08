package middleware

import (
	"github.com/goravel/framework/contracts/http"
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
	session := ctx.Request().Session()
	if session != nil {
		if session.Get("user_id") != nil {
			ctx.Response().Redirect(http.StatusFound, "/dashboard").Render()
			return
		}
		if session.Get("admin_id") != nil {
			ctx.Response().Redirect(http.StatusFound, "/admin/dashboard").Render()
			return
		}
	}

	ctx.Request().Next()
}
