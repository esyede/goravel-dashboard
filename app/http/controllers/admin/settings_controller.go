package admin

import (
	"fmt"
	"slices"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	inertia "github.com/romsar/gonertia/v3"

	app "goravel/app/http"
	"goravel/app/services"
	"goravel/app/support"
)

// settingsForm maps request fields to whitelisted setting keys (I12).
var settingsForm = map[string]string{
	"name":               "app.name",
	"support_email":      "app.support_email",
	"default_locale":     "app.default_locale",
	"signup_enabled":     "auth.signup_enabled",
	"maintenance":        "app.maintenance",
	"two_factor_enabled": "security.two_factor_enabled",
	"require_admin_2fa":  "security.require_admin_2fa",
}

type SettingsController struct {
	settings *services.SettingsService
}

func NewSettingsController() *SettingsController {
	return &SettingsController{
		settings: services.NewSettingsService(),
	}
}

// Index renders the grouped system settings form (§6, M9-1).
func (r *SettingsController) Index(ctx http.Context) http.Response {
	return app.NewInertiaResponse(ctx, "admin/settings/index", inertia.Props{
		"settings": r.settings.All(ctx),
	})
}

// Update stores the whitelisted settings and logs the change (§6, M9-1).
func (r *SettingsController) Update(ctx http.Context) http.Response {
	values := map[string]string{}
	for field, key := range settingsForm {
		values[key] = ctx.Request().Input(field)
	}

	// Coherence: requiring admin 2FA means nothing while the feature itself is
	// off (the middleware no-ops) — never store that combination.
	if values["security.two_factor_enabled"] != "true" {
		values["security.require_admin_2fa"] = "false"
	}

	if errors := r.settings.Update(values); len(errors) > 0 {
		fieldErrors := map[string]string{}
		for field, key := range settingsForm {
			if message, ok := errors[key]; ok {
				fieldErrors[field] = message
			}
		}
		support.FlashErrors(ctx, fieldErrors)
		return ctx.Response().Redirect(http.StatusFound, "/admin/settings")
	}

	if err := services.Log(ctx, "admin.settings_changed", "", nil, nil, map[string]any{"keys": sortedKeys(values)}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "admin.settings.updated")
	return ctx.Response().Redirect(http.StatusFound, "/admin/settings")
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	return keys
}

// ShowTwoFactor renders the admin 2FA management page (§6, M12-3).
func (r *SettingsController) ShowTwoFactor(ctx http.Context) http.Response {
	if !services.TwoFactorEnabled(ctx) {
		return app.NewInertiaError(ctx, http.StatusNotFound)
	}

	return app.NewInertiaResponse(ctx, "admin/settings/two-factor", inertia.Props{
		"twoFactor": map[string]any{"confirmed": support.Admin(ctx).TOTPConfirmedAt != nil},
	})
}

// EnableTwoFactor starts the setup (no code) or confirms it (with code) — the
// §6 map has one enable route for both phases (M12-3).
func (r *SettingsController) EnableTwoFactor(ctx http.Context) http.Response {
	if !services.TwoFactorEnabled(ctx) {
		return app.NewInertiaError(ctx, http.StatusNotFound)
	}

	admin := support.Admin(ctx)
	twoFactor := services.NewTwoFactorService()
	page := "/admin/settings/two-factor"

	if code := ctx.Request().Input("code"); code != "" {
		codes, err := twoFactor.Confirm(admin, code)
		if err != nil {
			support.FlashServiceError(ctx, err)
			// Keep the same QR on screen: the admin already scanned it.
			if secret, qr, pendingErr := twoFactor.PendingSetup(admin, admin.Email); pendingErr == nil {
				support.FlashTwoFactorSetup(ctx, qr, secret)
			}

			return ctx.Response().Redirect(http.StatusFound, page)
		}

		if err := services.Log(ctx, "2fa.enabled", "admin", &admin.ID, nil, nil); err != nil {
			facades.Log().Error(fmt.Sprintf("activity log: %v", err))
		}

		support.FlashRecoveryCodes(ctx, codes)
		support.FlashSuccess(ctx, "settings.two_factor.enabled")

		return ctx.Response().Redirect(http.StatusFound, page)
	}

	secret, qr, err := twoFactor.Setup(admin, admin.Email)
	if err != nil {
		support.FlashError(ctx, services.SetupErrorKey(err))

		return ctx.Response().Redirect(http.StatusFound, page)
	}

	support.FlashTwoFactorSetup(ctx, qr, secret)

	return ctx.Response().Redirect(http.StatusFound, page)
}

// DisableTwoFactor turns 2FA off (valid code required, I16).
func (r *SettingsController) DisableTwoFactor(ctx http.Context) http.Response {
	if !services.TwoFactorEnabled(ctx) {
		return app.NewInertiaError(ctx, http.StatusNotFound)
	}

	admin := support.Admin(ctx)

	if err := services.NewTwoFactorService().Disable(admin, ctx.Request().Input("code")); err != nil {
		support.FlashServiceError(ctx, err)

		return ctx.Response().Redirect(http.StatusFound, "/admin/settings/two-factor")
	}

	if err := services.Log(ctx, "2fa.disabled", "admin", &admin.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "settings.two_factor.disabled")

	return ctx.Response().Redirect(http.StatusFound, "/admin/settings/two-factor")
}

// RegenerateRecoveryCodes mints a fresh batch shown once (I16).
func (r *SettingsController) RegenerateRecoveryCodes(ctx http.Context) http.Response {
	if !services.TwoFactorEnabled(ctx) {
		return app.NewInertiaError(ctx, http.StatusNotFound)
	}

	admin := support.Admin(ctx)

	codes, err := services.NewTwoFactorService().RegenerateRecovery(admin)
	if err != nil {
		support.FlashServiceError(ctx, err)

		return ctx.Response().Redirect(http.StatusFound, "/admin/settings/two-factor")
	}

	support.FlashRecoveryCodes(ctx, codes)
	support.FlashSuccess(ctx, "settings.two_factor.recovery_generated")

	return ctx.Response().Redirect(http.StatusFound, "/admin/settings/two-factor")
}
