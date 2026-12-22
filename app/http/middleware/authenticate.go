package middleware

import (
	"github.com/goravel/framework/contracts/http"
	goravelsession "github.com/goravel/framework/session"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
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

	guard := support.Guard(ctx, support.UserGuard)
	if !guard.Check() {
		ctx.Response().Redirect(http.StatusFound, "/login").Render()
		return
	}

	var user models.User
	if err := support.LoadGuardAccount(ctx, support.UserGuard, &user); err != nil {
		if !support.AccountGone(err) {
			_ = views.RenderFailure(ctx, "load account", err).Render()
			return
		}
		// The account is gone: drop the stale login.
		support.LogoutGuard(ctx, support.UserGuard)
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

	// Devices: a session whose device was signed out (from the devices page,
	// the new-device email or the admin panel) ends here. Impersonation is an
	// admin's session, not one of the member's devices.
	if session.Get(support.ImpersonatorKey) == nil && services.FeatureEnabled(ctx, services.FeatureDevices) {
		active, err := services.NewDeviceService().CheckDevice(ctx, &user)
		if err != nil {
			_ = views.RenderFailure(ctx, "check device", err).Render()
			return
		}
		if !active {
			_ = session.Invalidate()
			support.FlashError(ctx, "devices.signed_out")
			goravelsession.WriteCookie(ctx, ctx.Request().Session())
			ctx.Response().Redirect(http.StatusFound, "/login").Render()
			return
		}
	}

	ctx.WithValue("user", &user)
	ctx.Request().Next()
}
