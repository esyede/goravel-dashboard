package middleware

import (
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	goravelsession "github.com/goravel/framework/session"

	"goravel/app/models"
	"goravel/app/support"
)

type authenticate struct {
}

// Authenticate requires a logged-in member and reloads the account on every request (§4.3, I9).
func Authenticate() http.Middleware {
	return &authenticate{}
}

func (r *authenticate) Signature() string {
	return "authenticate"
}

func (r *authenticate) Handle(ctx http.Context) {
	session := ctx.Request().Session()
	if session == nil {
		ctx.Response().Redirect(http.StatusFound, "/login").Render()
		return
	}

	userID := session.Get("user_id")
	if userID == nil {
		ctx.Response().Redirect(http.StatusFound, "/login").Render()
		return
	}

	var user models.User
	if err := facades.Orm().Query().Where("id", userID).FirstOrFail(&user); err != nil {
		session.Forget("user_id")
		ctx.Response().Redirect(http.StatusFound, "/login").Render()
		return
	}

	if user.SuspendedAt != nil {
		_ = session.Invalidate()
		support.FlashError(ctx, "auth.suspended")
		// Invalidate rotated the session id mid-request: re-send the cookie so the flash survives.
		goravelsession.WriteCookie(ctx, ctx.Request().Session())
		ctx.Response().Redirect(http.StatusFound, "/login").Render()
		return
	}

	ctx.WithValue("user", &user)
	ctx.Request().Next()
}
