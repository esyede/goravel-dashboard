package controllers

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

type SettingsController struct {
	auth *services.AuthService
}

func NewSettingsController() *SettingsController {
	return &SettingsController{
		auth: services.NewAuthService(),
	}
}

// ShowProfile renders account settings (§6, M5-1).
func (r *SettingsController) ShowProfile(ctx http.Context) http.Response {
	p := views.NewPage(ctx)
	p.Title = p.T("settings.profile.title")
	p.Subtitle = p.T("settings.profile.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.account.label")}, {Label: p.Title}}
	user := support.User(ctx)

	summary := views.ProfileSummary{
		Email:     user.Email,
		Joined:    support.StampTime(p.TimeZone(), user.CreatedAt, "d-m-Y").Text,
		Teams:     len(services.TeamsOf(user)),
		TwoFactor: user.TOTPConfirmedAt != nil,
		KYCStatus: "none",
	}
	if latest := services.NewKYCService().Latest(user); latest != nil {
		summary.KYCStatus = latest.Status
	}

	return views.Render(ctx, http.StatusOK, views.Profile(p, views.ProfileForm{Name: user.Name, Locale: user.Locale, Timezone: user.Timezone}, summary))
}

// UpdateProfile stores name, locale and display timezone (§6).
func (r *SettingsController) UpdateProfile(ctx http.Context) http.Response {
	validator, err := ctx.Request().Validate(map[string]any{
		"name":   "required",
		"locale": "required|in:en,id",
	})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
	}

	if validator.Fails() {
		support.FlashErrors(ctx, support.FlattenErrors(validator.Errors().All()))
		return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
	}

	// "" follows the app's zone; a form without the field keeps the stored
	// one, and so does a locked zone (it is not the member's to change).
	timezone, sent := ctx.Request().All()["timezone"]
	sent = sent && !support.TimezoneLocked()
	zone := strings.TrimSpace(fmt.Sprint(timezone))
	if _, ok := support.LoadZone(zone); sent && zone != "" && !ok {
		support.FlashErrors(ctx, map[string]string{"timezone": "settings.profile.timezone_invalid"})
		return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
	}

	user := support.User(ctx)
	user.Name = strings.TrimSpace(ctx.Request().Input("name"))
	user.Locale = ctx.Request().Input("locale")
	columns := map[string]any{"name": user.Name, "locale": user.Locale}
	if sent {
		user.Timezone = zone
		columns["timezone"] = zone
		support.ForgetZone(ctx)
	}

	// Only the form's columns (see CompleteOnboarding).
	if _, err := facades.Orm().Query().Model(&models.User{}).Where("id", user.ID).
		Update(columns); err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
	}

	support.FlashSuccess(ctx, "settings.profile.updated")
	return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
}

// RequestEmailChange mails a confirmation link to the new address (I6, M5-1).
func (r *SettingsController) RequestEmailChange(ctx http.Context) http.Response {
	validator, err := ctx.Request().Validate(map[string]any{
		"email": "required|email",
	})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
	}

	if validator.Fails() {
		support.FlashErrors(ctx, support.FlattenErrors(validator.Errors().All()))
		return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
	}

	user := support.User(ctx)
	email := services.NormalizeEmail(ctx.Request().Input("email"))

	// Whoever controls the address controls the account (magic-link login):
	// an impersonating admin may not move it, and 2FA accounts confirm the
	// change with a current app code.
	if ctx.Request().Session().Get(support.ImpersonatorKey) != nil {
		support.FlashError(ctx, "auth.email_change.impersonating")
		return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
	}
	if user.TOTPConfirmedAt != nil {
		if err := services.NewTwoFactorService().Verify(user, ctx.Request().Input("code")); err != nil {
			support.FlashServiceError(ctx, err)
			return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
		}
	}

	var taken models.User
	if err := facades.Orm().Query().Where("email", email).FirstOrFail(&taken); err == nil && taken.ID != user.ID {
		support.FlashError(ctx, "auth.email_change.taken")
		return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
	}

	raw, err := r.auth.RequestEmailChange(user, email)
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
	}

	// The confirmation mail goes to the new address in the actor's locale (M5-1).
	if err := services.NewMailService().Send("auth.email_change", user.Locale, email, map[string]string{
		"link":    support.Link("/login/magic/", raw),
		"minutes": strconv.Itoa(services.EmailChangeMinutes()),
	}); err != nil {
		facades.Log().Error("send email change mail: " + err.Error())
	}

	if err := services.Log(ctx, "user.email_change_requested", "user", &user.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "auth.email_change.sent")
	return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
}

// ShowTwoFactor renders the 2FA management page (§6, M12-2).
func (r *SettingsController) ShowTwoFactor(ctx http.Context) http.Response {
	if !services.TwoFactorEnabled(ctx) && support.User(ctx).TOTPConfirmedAt == nil {
		return views.MemberErrorPage(ctx, http.StatusNotFound)
	}

	p := views.NewPage(ctx)
	p.Title = p.T("settings.two_factor.title")
	p.Subtitle = p.T("settings.two_factor.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("settings.profile.title"), Href: "/settings/profile"}, {Label: p.Title}}

	user := support.User(ctx)

	return views.Render(ctx, http.StatusOK, views.MemberTwoFactor(p, user.TOTPConfirmedAt != nil, PasskeyPanel(ctx, user, "/settings/two-factor")))
}

// PasskeyOptions starts adding a passkey (JSON for the browser).
func (r *SettingsController) PasskeyOptions(ctx http.Context) http.Response {
	return PasskeyOptions(ctx, support.User(ctx))
}

// StorePasskey finishes adding a passkey.
func (r *SettingsController) StorePasskey(ctx http.Context) http.Response {
	user := support.User(ctx)

	return PasskeyStore(ctx, user, "user", user.ID, "/settings/two-factor")
}

// DestroyPasskey removes one passkey.
func (r *SettingsController) DestroyPasskey(ctx http.Context) http.Response {
	user := support.User(ctx)

	return PasskeyDestroy(ctx, user, "user", user.ID, "/settings/two-factor")
}

// EnableTwoFactor starts the setup (no code) or confirms it (with code) — the
// §6 map has one enable route for both phases (M12-2).
func (r *SettingsController) EnableTwoFactor(ctx http.Context) http.Response {
	if !services.TwoFactorEnabled(ctx) {
		return views.MemberErrorPage(ctx, http.StatusNotFound)
	}

	user := support.User(ctx)
	twoFactor := services.NewTwoFactorService()
	page := "/settings/two-factor"

	if code := ctx.Request().Input("code"); code != "" {
		codes, err := twoFactor.Confirm(user, code)
		if err != nil {
			support.FlashServiceError(ctx, err)
			// Keep the same QR on screen: the user already scanned it.
			if secret, qr, pendingErr := twoFactor.PendingSetup(user, user.Email); pendingErr == nil {
				support.FlashTwoFactorSetup(ctx, qr, secret)
			}
			return ctx.Response().Redirect(http.StatusFound, page)
		}

		if err := services.Log(ctx, "2fa.enabled", "user", &user.ID, nil, nil); err != nil {
			facades.Log().Error(fmt.Sprintf("activity log: %v", err))
		}

		support.FlashRecoveryCodes(ctx, codes)
		support.FlashSuccess(ctx, "settings.two_factor.enabled")

		return ctx.Response().Redirect(http.StatusFound, page)
	}

	secret, qr, err := twoFactor.Setup(user, user.Email)
	if err != nil {
		support.FlashError(ctx, services.SetupErrorKey(err))
		return ctx.Response().Redirect(http.StatusFound, page)
	}

	support.FlashTwoFactorSetup(ctx, qr, secret)
	return ctx.Response().Redirect(http.StatusFound, page)
}

// DisableTwoFactor turns 2FA off (valid code required, I16).
func (r *SettingsController) DisableTwoFactor(ctx http.Context) http.Response {
	if !services.TwoFactorEnabled(ctx) && support.User(ctx).TOTPConfirmedAt == nil {
		return views.MemberErrorPage(ctx, http.StatusNotFound)
	}

	user := support.User(ctx)

	if err := services.NewTwoFactorService().Disable(user, ctx.Request().Input("code")); err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/settings/two-factor")
	}

	if err := services.Log(ctx, "2fa.disabled", "user", &user.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "settings.two_factor.disabled")
	return ctx.Response().Redirect(http.StatusFound, "/settings/two-factor")
}

// RegenerateRecoveryCodes mints a fresh batch shown once (I16).
func (r *SettingsController) RegenerateRecoveryCodes(ctx http.Context) http.Response {
	if !services.TwoFactorEnabled(ctx) && support.User(ctx).TOTPConfirmedAt == nil {
		return views.MemberErrorPage(ctx, http.StatusNotFound)
	}

	user := support.User(ctx)

	codes, err := services.NewTwoFactorService().RegenerateRecovery(user, ctx.Request().Input("code"))
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/settings/two-factor")
	}

	support.FlashRecoveryCodes(ctx, codes)
	support.FlashSuccess(ctx, "settings.two_factor.recovery_generated")
	return ctx.Response().Redirect(http.StatusFound, "/settings/two-factor")
}

// Export streams the user's own data as a JSON download (I17, D15, M13-2).
func (r *SettingsController) Export(ctx http.Context) http.Response {
	user := support.User(ctx)

	bundle, err := services.NewUserService().Export(user)
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
	}

	if err := services.Log(ctx, "user.exported", "user", &user.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	payload, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
	}

	// Data, not Stream: goravel/fiber v1.18.1's StreamResponse races on its
	// error (goravel/goravel#1039), and the payload is in memory anyway.
	return ctx.Response().
		Header("Content-Disposition", `attachment; filename="user-data.json"`).
		Data(http.StatusOK, "application/json; charset=utf-8", payload)
}

// Destroy deletes the account on the user's own request (I17, D15, M13-2).
func (r *SettingsController) Destroy(ctx http.Context) http.Response {
	user := support.User(ctx)

	if ctx.Request().Input("confirm") != "DELETE" {
		support.FlashError(ctx, "settings.profile.delete_confirm_error")
		return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
	}

	if err := services.NewUserService().Delete(user); err != nil {
		if errors.Is(err, services.ErrUserGone) {
			support.LogoutGuard(ctx, support.UserGuard)
			support.FlashSuccess(ctx, "settings.profile.deleted")
			return ctx.Response().Redirect(http.StatusFound, "/login")
		}
		if errors.Is(err, services.ErrUserOwnsTeams) {
			support.FlashError(ctx, "settings.profile.delete_owns_teams")
		} else {
			support.FlashError(ctx, "app.errors.server")
		}

		return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
	}

	if err := services.NewMailService().Send("account.deleted", user.Locale, user.Email, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("account deleted mail: %v", err))
	}

	// Logout first so the audit row lands as system with no dangling actor (I17).
	support.LogoutGuard(ctx, support.UserGuard)

	if err := services.Log(ctx, "user.deleted", "user", &user.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "settings.profile.deleted")
	return ctx.Response().Redirect(http.StatusFound, "/login")
}
