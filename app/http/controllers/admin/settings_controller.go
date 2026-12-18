package admin

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/http/controllers"
	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// settingsForm maps request fields to whitelisted setting keys (I12).
var settingsForm = map[string]string{
	"name":               "app.name",
	"support_email":      "app.support_email",
	"default_locale":     "app.default_locale",
	"lock_locale":        "app.lock_locale",
	"timezone":           "app.display_timezone",
	"lock_timezone":      "app.lock_timezone",
	"signup_enabled":     "auth.signup_enabled",
	"maintenance":        "app.maintenance",
	"two_factor_enabled": "security.two_factor_enabled",
	"require_admin_2fa":  "security.require_admin_2fa",
	"passkey_enabled":    "security.passkey_enabled",
}

// settingsCardOf is the card holding each request field: a card's Save
// button posts its own fields only.
var settingsCardOf = map[string]string{
	"name": "app", "support_email": "app", "default_locale": "app", "lock_locale": "app",
	"timezone": "app", "lock_timezone": "app",
	"signup_enabled":     "access",
	"maintenance":        "maintenance",
	"two_factor_enabled": "security", "require_admin_2fa": "security", "passkey_enabled": "security",
}

// cardSettings are the registry fields of one card; card "" (the whole form
// at once) holds them all.
func cardSettings(card string) []services.SettingField {
	switch card {
	case "":
		return systemCards()
	case "access":
		return services.TeamSettings
	case "mail":
		return services.MailSettings
	case "retention":
		return services.RetentionSettings
	case "login_guard":
		return services.LoginGuardSettings
	}

	return nil
}

type SettingsController struct {
	settings *services.SettingsService
}

func NewSettingsController() *SettingsController {
	return &SettingsController{
		settings: services.NewSettingsService(),
	}
}

// settingsBools are switches: an unchecked box is not posted, so a missing
// value means "false".
var settingsBools = []string{"lock_locale", "lock_timezone", "signup_enabled", "maintenance", "two_factor_enabled", "require_admin_2fa", "passkey_enabled"}

// Index renders the grouped system settings form (§6, M9-1).
func (r *SettingsController) Index(ctx http.Context) http.Response {
	p := r.page(ctx)
	all := r.settings.All(ctx)

	return views.Render(ctx, http.StatusOK, views.AdminSettings(p, views.SettingsForm{
		Name: all["app.name"], SupportEmail: all["app.support_email"], DefaultLocale: all["app.default_locale"],
		LockLocale:    all["app.lock_locale"] == "true",
		Timezone:      r.settings.String(ctx, "app.display_timezone"),
		LockTimezone:  all["app.lock_timezone"] == "true",
		SignupEnabled: all["auth.signup_enabled"] == "true", Maintenance: all["app.maintenance"] == "true",
		TwoFactor: all["security.two_factor_enabled"] == "true", RequireAdmin2F: all["security.require_admin_2fa"] == "true",
		Passkey:    all["security.passkey_enabled"] == "true",
		Teams:      settingInputs(ctx, p, services.TeamSettings, nil, nil),
		Mail:       settingInputs(ctx, p, services.MailSettings, nil, nil),
		Retention:  settingInputs(ctx, p, services.RetentionSettings, nil, nil),
		Login:      settingInputs(ctx, p, services.LoginGuardSettings, nil, nil),
		Suppressed: suppressedCount(),
	}))
}

// suppressedCount is the number of addresses on the mail suppression list.
func suppressedCount() int64 {
	count, err := facades.Orm().Query().Model(&models.MailSuppression{}).Count()
	if err != nil {
		facades.Log().Error("count mail suppressions: " + err.Error())
	}

	return count
}

// systemCards are the field lists of the System page's cards.
func systemCards() []services.SettingField {
	cards := append(slices.Clone(services.TeamSettings), services.MailSettings...)
	cards = append(cards, services.RetentionSettings...)

	return append(cards, services.LoginGuardSettings...)
}

func (r *SettingsController) page(ctx http.Context) *views.Page {
	p := views.NewAdminPage(ctx)
	p.Title = p.T("admin.settings.title")
	p.Subtitle = p.T("admin.settings.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.T("ui.admin.settings"), Href: "/admin/settings"}, {Label: p.T("ui.admin.settings_system")}}

	return p
}

func (r *SettingsController) notFound(ctx http.Context) http.Response {
	return views.RenderError(ctx, http.StatusNotFound)
}

// Update stores the whitelisted settings and logs the change (§6, M9-1).
func (r *SettingsController) Update(ctx http.Context) http.Response {
	values := map[string]string{}
	posted := ctx.Request().All()
	card := ctx.Request().Input("card")
	holds := func(name string) bool { return card == "" || card == name }
	for field, key := range settingsForm {
		if !holds(settingsCardOf[field]) {
			continue
		}
		if _, sent := posted[field]; field == "timezone" && !sent {
			continue // an older form without the field keeps the stored zone
		}
		values[key] = ctx.Request().Input(field)
		if slices.Contains(settingsBools, field) && values[key] == "" {
			values[key] = "false"
		}
	}
	// The Teams, Mail, Retention and Login protection cards; a card left out of the request (an
	// older form) keeps its stored values.
	cards := readSettingInputs(ctx, cardSettings(card))
	// An unchecked switch is not posted: it counts as sent (false) when its
	// card is posted, or another field of its card is.
	postedCards := map[string]bool{}
	for _, field := range cardSettings(card) {
		if _, sent := posted[views.SettingFormName(field.Key)]; sent {
			spec, _ := services.SettingSpec(field.Key)
			postedCards[spec.Group] = true
		}
	}
	for key, value := range cards {
		spec, _ := services.SettingSpec(key)
		_, sent := posted[views.SettingFormName(key)]
		if sent || value == services.ClearSecret || (spec.Kind == services.KindBool && (card != "" || postedCards[spec.Group])) {
			values[key] = value
		}
	}
	changed := changedSettingKeys(ctx, values)

	// Coherence: requiring admin 2FA means nothing while the feature itself is
	// off (the middleware no-ops) — never store that combination.
	if holds("security") && values["security.two_factor_enabled"] != "true" {
		values["security.require_admin_2fa"] = "false"
		values["security.passkey_enabled"] = "false"
	}

	if errors := r.settings.Update(values); len(errors) > 0 {
		fieldErrors := map[string]string{}
		for field, key := range settingsForm {
			if message, ok := errors[key]; ok {
				fieldErrors[field] = message
			}
		}
		if views.IsHtmx(ctx) {
			p := r.page(ctx)
			for field, key := range fieldErrors {
				p.Errors[field] = p.T(key)
			}
			// The other cards show what is stored.
			shown := map[string]string{}
			for _, key := range settingsForm {
				shown[key] = r.settings.String(ctx, key)
			}
			for _, field := range systemCards() {
				shown[field.Key] = r.settings.String(ctx, field.Key)
			}
			maps.Copy(shown, values)
			return views.Render(ctx, http.StatusUnprocessableEntity, views.AdminSettings(p, views.SettingsForm{
				Name: shown["app.name"], SupportEmail: shown["app.support_email"], DefaultLocale: shown["app.default_locale"],
				LockLocale:    shown["app.lock_locale"] == "true",
				Timezone:      shown["app.display_timezone"],
				LockTimezone:  shown["app.lock_timezone"] == "true",
				SignupEnabled: shown["auth.signup_enabled"] == "true", Maintenance: shown["app.maintenance"] == "true",
				TwoFactor: shown["security.two_factor_enabled"] == "true", RequireAdmin2F: shown["security.require_admin_2fa"] == "true",
				Passkey:    shown["security.passkey_enabled"] == "true",
				Teams:      settingInputs(ctx, p, services.TeamSettings, shown, errors),
				Mail:       settingInputs(ctx, p, services.MailSettings, shown, errors),
				Retention:  settingInputs(ctx, p, services.RetentionSettings, shown, errors),
				Login:      settingInputs(ctx, p, services.LoginGuardSettings, shown, errors),
				Suppressed: suppressedCount(),
			}))
		}
		for _, field := range systemCards() {
			if message, ok := errors[field.Key]; ok {
				fieldErrors[views.SettingFormName(field.Key)] = message
			}
		}
		support.FlashErrors(ctx, fieldErrors)
		return ctx.Response().Redirect(http.StatusFound, "/admin/settings")
	}

	slices.Sort(changed)
	if err := services.Log(ctx, "admin.settings_changed", "", nil, nil, map[string]any{"keys": changed}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "admin.settings.updated")
	return ctx.Response().Redirect(http.StatusFound, "/admin/settings")
}

// TestMail sends a test email to the signed-in admin with the saved SMTP
// settings, synchronously, and reports the outcome inline.
func (r *SettingsController) TestMail(ctx http.Context) http.Response {
	p := views.NewAdminPage(ctx)
	admin := support.Admin(ctx)
	if err := services.NewMailService().SendNow("mail.test", p.Locale, admin.Email, nil); err != nil {
		facades.Log().Warning(fmt.Sprintf("test mail: %v", err))
		return views.Render(ctx, http.StatusOK, views.TestResult(false, p.Tf("admin.settings.mail_test_failed", map[string]string{"error": err.Error()})))
	}
	if err := services.Log(ctx, "admin.mail_tested", "", nil, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	return views.Render(ctx, http.StatusOK, views.TestResult(true, p.Tf("admin.settings.mail_test_sent", map[string]string{"email": admin.Email})))
}

// ShowTwoFactor renders the admin 2FA management page (§6, M12-3).
func (r *SettingsController) ShowTwoFactor(ctx http.Context) http.Response {
	if !services.TwoFactorEnabled(ctx) && !services.AdminMFARequired(ctx) && support.Admin(ctx).TOTPConfirmedAt == nil {
		return r.notFound(ctx)
	}

	p := views.NewAdminPage(ctx)
	p.Title = p.T("settings.two_factor.title")
	p.Subtitle = p.T("settings.two_factor.subtitle")
	p.Crumbs = []views.Crumb{
		{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"},
		{Label: p.T("admin.settings.title"), Href: "/admin/settings"},
		{Label: p.Title},
	}

	admin := support.Admin(ctx)

	return views.Render(ctx, http.StatusOK, views.AdminTwoFactor(p, admin.TOTPConfirmedAt != nil, controllers.PasskeyPanel(ctx, admin, "/admin/settings/two-factor")))
}

// PasskeyOptions starts adding a passkey (JSON for the browser).
func (r *SettingsController) PasskeyOptions(ctx http.Context) http.Response {
	return controllers.PasskeyOptions(ctx, support.Admin(ctx))
}

// StorePasskey finishes adding a passkey.
func (r *SettingsController) StorePasskey(ctx http.Context) http.Response {
	admin := support.Admin(ctx)

	return controllers.PasskeyStore(ctx, admin, "admin", admin.ID, "/admin/settings/two-factor")
}

// DestroyPasskey removes one passkey.
func (r *SettingsController) DestroyPasskey(ctx http.Context) http.Response {
	admin := support.Admin(ctx)

	return controllers.PasskeyDestroy(ctx, admin, "admin", admin.ID, "/admin/settings/two-factor")
}

// EnableTwoFactor starts the setup (no code) or confirms it (with code) — the
// §6 map has one enable route for both phases (M12-3).
func (r *SettingsController) EnableTwoFactor(ctx http.Context) http.Response {
	if !services.TwoFactorEnabled(ctx) && !services.AdminMFARequired(ctx) {
		return r.notFound(ctx)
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
	if facades.Config().GetBool("app.admin_require_mfa") {
		return views.RenderError(ctx, http.StatusForbidden)
	}
	if !services.TwoFactorEnabled(ctx) && !services.AdminMFARequired(ctx) && support.Admin(ctx).TOTPConfirmedAt == nil {
		return r.notFound(ctx)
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
	if !services.TwoFactorEnabled(ctx) && !services.AdminMFARequired(ctx) && support.Admin(ctx).TOTPConfirmedAt == nil {
		return r.notFound(ctx)
	}

	admin := support.Admin(ctx)

	codes, err := services.NewTwoFactorService().RegenerateRecovery(admin, ctx.Request().Input("code"))
	if err != nil {
		support.FlashServiceError(ctx, err)

		return ctx.Response().Redirect(http.StatusFound, "/admin/settings/two-factor")
	}

	support.FlashRecoveryCodes(ctx, codes)
	support.FlashSuccess(ctx, "settings.two_factor.recovery_generated")

	return ctx.Response().Redirect(http.StatusFound, "/admin/settings/two-factor")
}

// GDriveConnect opens Google's consent screen (step 1 of "Connect Google
// Drive", in a new tab); the state and PKCE verifier wait in the session
// for the address the admin pastes back (GDriveVerify).
func (r *SettingsController) GDriveConnect(ctx http.Context) http.Response {
	clientID, _ := services.GDriveClient()
	if clientID == "" {
		support.FlashError(ctx, services.ErrGDriveNoClient.Error())

		return ctx.Response().Redirect(http.StatusSeeOther, "/admin/features")
	}
	verifier, challenge := services.GDrivePKCE()
	state := services.GDriveState()
	session := ctx.Request().Session()
	session.Put("gdrive_state", state)
	session.Put("gdrive_verifier", verifier)

	return ctx.Response().Redirect(http.StatusFound, services.GDriveAuthURL(clientID, state, challenge))
}

// GDriveVerify takes the pasted address (step 3): only with the state of
// this session (OAuth CSRF) it connects the account, makes the backup
// folder and switches backups on. A failure re-renders the modal.
func (r *SettingsController) GDriveVerify(ctx http.Context) http.Response {
	pasted := ctx.Request().Input("gdrive_url")
	fail := func(err error) http.Response {
		reason := services.ErrGDriveExchange.Error()
		for _, known := range []error{services.ErrGDriveNoClient, services.ErrGDriveBadURL, services.ErrGDriveDenied, services.ErrGDriveState, services.ErrGDriveExchange} {
			if errors.Is(err, known) {
				reason = known.Error()
			}
		}
		p := views.NewAdminPage(ctx)

		return NewFeatureController().renderBackupSettings(ctx, http.StatusUnprocessableEntity, pasted, p.T(reason))
	}
	code, state, err := services.GDriveParseRedirect(pasted)
	if err != nil {
		return fail(err)
	}
	session := ctx.Request().Session()
	expected, _ := session.Get("gdrive_state").(string)
	verifier, _ := session.Get("gdrive_verifier").(string)
	if expected == "" || state != expected {
		return fail(services.ErrGDriveState)
	}
	_ = session.Forget("gdrive_state")
	_ = session.Forget("gdrive_verifier")
	if _, err := services.GDriveConnect(code, verifier); err != nil {
		return fail(err)
	}
	logGDrive(ctx, "gdrive.refresh_token", "gdrive.folder_id", "backup.disk", services.FeatureSettingKey(services.FeatureBackup))
	support.FlashSuccess(ctx, "ui.features.gdrive_done")

	return views.Redirect(ctx, "/admin/features")
}

// GDriveDisconnect forgets the connected account and its folder; the grant
// itself is revoked in the Google account's third-party access.
func (r *SettingsController) GDriveDisconnect(ctx http.Context) http.Response {
	if err := services.GDriveDisconnect(); err != nil {
		facades.Log().Error(err.Error())
		support.FlashError(ctx, "app.errors.server")
	} else {
		logGDrive(ctx, "gdrive.refresh_token", "gdrive.folder_id")
		support.FlashSuccess(ctx, "ui.features.gdrive_disconnected")
	}

	return views.Redirect(ctx, "/admin/features")
}

func logGDrive(ctx http.Context, keys ...string) {
	props := map[string]any{"feature": services.FeatureBackup, "keys": keys}
	if err := services.Log(ctx, "admin.feature_settings_changed", "", nil, nil, props); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
}
