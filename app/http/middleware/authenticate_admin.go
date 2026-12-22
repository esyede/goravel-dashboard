package middleware

import (
	"github.com/goravel/framework/contracts/http"
	goravelsession "github.com/goravel/framework/session"

	"goravel/app/models"
	"goravel/app/support"
	"goravel/app/views"
)

type authenticateAdmin struct {
}

// AuthenticateAdmin requires a logged-in admin and reloads the account on every request (§4.3, I9).
// While impersonating the admin guard is logged out, so the panel stays unreachable (I10).
func AuthenticateAdmin() http.Middleware {
	return &authenticateAdmin{}
}

func (r *authenticateAdmin) Signature() string {
	return "authenticate_admin"
}

func (r *authenticateAdmin) Handle(ctx http.Context) {
	session := ctx.Request().Session()
	if session == nil {
		ctx.Response().Redirect(http.StatusFound, "/admin/login").Render()
		return
	}

	guard := support.Guard(ctx, support.AdminGuard)
	if !guard.Check() {
		ctx.Response().Redirect(http.StatusFound, "/admin/login").Render()
		return
	}

	var admin models.Admin
	if err := support.LoadGuardAccount(ctx, support.AdminGuard, &admin); err != nil {
		if !support.AccountGone(err) {
			_ = views.RenderFailure(ctx, "load account", err).Render()
			return
		}
		// The account is gone: drop the stale login.
		support.LogoutGuard(ctx, support.AdminGuard)
		ctx.Response().Redirect(http.StatusFound, "/admin/login").Render()
		return
	}

	if admin.SuspendedAt != nil {
		_ = session.Invalidate()
		support.FlashError(ctx, "admin.suspended")
		// Invalidate rotated the session id mid-request: re-send the cookie so the flash survives.
		goravelsession.WriteCookie(ctx, ctx.Request().Session())
		ctx.Response().Redirect(http.StatusFound, "/admin/login").Render()
		return
	}

	ctx.WithValue("admin", &admin)
	ctx.Request().Next()
}
