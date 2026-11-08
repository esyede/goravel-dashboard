package middleware

import (
	"strings"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/services"
	"goravel/app/support"
)

// requireAdminTwoFactorAllow stays reachable while setup is mandatory (I16).
var requireAdminTwoFactorAllow = []string{
	"/admin/settings/two-factor",
	"/admin/logout",
}

type requireAdminTwoFactor struct {
}

// RequireAdminTwoFactor keeps admins without 2FA on the setup route while
// security.require_admin_2fa is on (I16, M12-3). Logout always works.
func RequireAdminTwoFactor() http.Middleware {
	return &requireAdminTwoFactor{}
}

func (r *requireAdminTwoFactor) Signature() string {
	return "require_admin_two_factor"
}

func (r *requireAdminTwoFactor) Handle(ctx http.Context) {
	admin := support.Admin(ctx)
	if admin == nil || admin.TOTPConfirmedAt != nil ||
		!services.TwoFactorEnabled(ctx) ||
		!services.NewSettingsService().Bool(ctx, "security.require_admin_2fa") {
		ctx.Request().Next()
		return
	}

	for _, prefix := range requireAdminTwoFactorAllow {
		if strings.HasPrefix(ctx.Request().Path(), prefix) {
			ctx.Request().Next()
			return
		}
	}

	support.FlashError(ctx, "admin.two_factor.required")

	ctx.Response().Redirect(http.StatusFound, "/admin/settings/two-factor").Render()
}
