package middleware

import (
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	goravelsession "github.com/goravel/framework/session"

	"goravel/app/models"
	"goravel/app/support"
)

type authenticateAdmin struct {
}

// AuthenticateAdmin requires a logged-in admin and reloads the account on every request (§4.3, I9).
// While impersonating there is no admin_id in the session, so the panel stays unreachable (I10).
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

	adminID := session.Get("admin_id")
	if adminID == nil {
		ctx.Response().Redirect(http.StatusFound, "/admin/login").Render()
		return
	}

	var admin models.Admin
	if err := facades.Orm().Query().Where("id", adminID).FirstOrFail(&admin); err != nil {
		session.Forget("admin_id")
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
