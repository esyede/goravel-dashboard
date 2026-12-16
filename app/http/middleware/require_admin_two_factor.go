package middleware

import (
	"strings"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

const adminTwoFactorSetup = "/admin/settings/two-factor"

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
	if admin == nil {
		views.RenderError(ctx, http.StatusForbidden).Render()
		return
	}
	path := ctx.Request().Path()
	setup := path == adminTwoFactorSetup || strings.HasPrefix(path, adminTwoFactorSetup+"/")
	if !setup && path != "/admin/logout" && admin.TOTPConfirmedAt == nil && services.AdminMFARequired(ctx) {
		support.FlashError(ctx, "admin.two_factor.required")
		ctx.Response().Redirect(http.StatusFound, "/admin/settings/two-factor").Render()
		return
	}
	if !admin.CanAccess(ctx.Request().Method(), path) {
		views.RenderError(ctx, http.StatusForbidden).Render()
		return
	}
	if !admin.IsPlatformOperator() && (path == "/admin" || path == "/admin/dashboard") {
		feature, destination, _, _ := admin.Section()
		if feature != "" && services.FeatureEnabled(ctx, feature) {
			ctx.Response().Redirect(http.StatusFound, destination).Render()
		} else if admin.TOTPConfirmedAt != nil || services.AdminMFARequired(ctx) || services.TwoFactorEnabled(ctx) {
			ctx.Response().Redirect(http.StatusFound, "/admin/settings/two-factor").Render()
		} else {
			views.RenderError(ctx, http.StatusForbidden).Render()
		}
		return
	}
	ctx.Request().Next()
}
