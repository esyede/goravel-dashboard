package admin

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/http/controllers"
	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

type AuthController struct {
	auth *services.AdminAuthService
}

func NewAuthController() *AuthController {
	return &AuthController{
		auth: services.NewAdminAuthService(),
	}
}

// ShowLogin renders the admin magic-link login page (§6, M6-2).
func (r *AuthController) ShowLogin(ctx http.Context) http.Response {
	return controllers.RenderLogin(ctx, "/admin/login/magic-link", "admin.login")
}

// MagicLink sends a single-use admin login link (D1, I5, M6-2).
func (r *AuthController) MagicLink(ctx http.Context) http.Response {
	validator, err := ctx.Request().Validate(map[string]any{
		"email": "required|email",
	})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/admin/login")
	}

	if validator.Fails() {
		support.FlashErrors(ctx, support.FlattenErrors(validator.Errors().All()))
		return ctx.Response().Redirect(http.StatusFound, "/admin/login")
	}

	email := services.NormalizeEmail(ctx.Request().Input("email"))

	raw, err := r.auth.RequestMagicLink(email)
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/admin/login")
	}

	if raw != "" {
		if err := r.sendMagicLinkMail(email, raw); err != nil {
			facades.Log().Error(fmt.Sprintf("send admin magic link mail: %v", err))
		}
	}

	support.FlashSuccess(ctx, "admin.magic_link_sent")
	return ctx.Response().Redirect(http.StatusFound, "/admin/login")
}

// ConsumeMagic logs the admin in through a magic link (D1, I5, M6-2).
// ShowMagic is the confirm-before-use page of an admin magic link (see
// controllers.AuthController.ShowMagic).
func (r *AuthController) ShowMagic(ctx http.Context) http.Response {
	raw := ctx.Request().Route("token")
	email, ok := r.auth.PreviewMagicLink(raw)
	if !ok {
		support.SecurityWarning(ctx, "magic_link_invalid", "admin")
		support.FlashServiceError(ctx, services.ErrAdminInvalidLink)
		return ctx.Response().Redirect(http.StatusFound, "/admin/login")
	}

	return controllers.RenderMagicConfirm(ctx, "/admin/login/magic/"+raw, services.PurposeLogin, email)
}

func (r *AuthController) ConsumeMagic(ctx http.Context) http.Response {
	admin, err := r.auth.ConsumeMagicLink(ctx.Request().Route("token"))
	if err != nil {
		if errors.Is(err, services.ErrAdminInvalidLink) {
			support.SecurityWarning(ctx, "magic_link_invalid", "admin")
		}
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/admin/login")
	}

	// 2FA accounts pass a second factor before the session starts (I16, M12-3).
	// Enrolled admins are challenged even while the feature is off.
	if admin.TOTPConfirmedAt != nil {
		services.StartTwoFactorChallenge(ctx, "admin", admin.ID)
		return ctx.Response().Redirect(http.StatusFound, "/login/2fa")
	}

	support.LoginAdmin(ctx, admin.ID)

	if err := services.Log(ctx, "admin.login", "admin", &admin.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	return ctx.Response().Redirect(http.StatusFound, "/admin/dashboard")
}

// Logout ends the admin session (§6, M6-2).
func (r *AuthController) Logout(ctx http.Context) http.Response {
	if admin := support.Admin(ctx); admin != nil {
		if err := services.Log(ctx, "admin.logout", "admin", &admin.ID, nil, nil); err != nil {
			facades.Log().Error(fmt.Sprintf("activity log: %v", err))
		}
	}
	if err := ctx.Request().Session().Invalidate(); err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/admin/dashboard")
	}

	return ctx.Response().Redirect(http.StatusFound, "/admin/login")
}

// sendMagicLinkMail sends the link mail through the template engine (§4.5, M10-2).
func (r *AuthController) sendMagicLinkMail(email, raw string) error {
	locale := "en"
	var admin models.Admin
	if err := facades.Orm().Query().Where("email", email).FirstOrFail(&admin); err == nil && admin.Locale != "" {
		locale = admin.Locale
	}

	return services.NewMailService().Send("admin.magic_link", locale, email, map[string]string{
		"link":    support.Link("/admin/login/magic/", raw),
		"minutes": strconv.Itoa(services.LinkMinutes()),
	})
}
