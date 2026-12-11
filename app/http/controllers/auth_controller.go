package controllers

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

type AuthController struct {
	auth *services.AuthService
}

func NewAuthController() *AuthController {
	return &AuthController{
		auth: services.NewAuthService(),
	}
}

// ShowLogin renders the magic-link login page (D1).
func (r *AuthController) ShowLogin(ctx http.Context) http.Response {
	services.StampLoginForm(ctx)

	return renderLogin(ctx, "/login/magic-link", "auth.login", services.TurnstileSiteKey(ctx))
}

// MagicLink answers the login form (D1, I5). It always says "check your
// email", so the form never reveals which addresses have an account: an
// account gets its login link, an unknown address a note that points to
// the register form (while signups are open). Bots and bounced addresses
// get the same answer without a mail.
func (r *AuthController) MagicLink(ctx http.Context) http.Response {
	validator, err := ctx.Request().Validate(map[string]any{
		"email": "required|email",
	})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/login")
	}

	if validator.Fails() {
		support.FlashErrors(ctx, support.FlattenErrors(validator.Errors().All()))
		return ctx.Response().Redirect(http.StatusFound, "/login")
	}

	// The Turnstile token was checked by the route's middleware, before the
	// rate limit counted this request.
	email := services.NormalizeEmail(ctx.Request().Input("email"))
	if answer := screenMailForm(ctx, email, "/login"); answer != nil {
		return answer
	}

	var user models.User
	if facades.Orm().Query().Where("email", email).FirstOrFail(&user) == nil {
		if err := mailLoginLink(&user); err != nil {
			facades.Log().Error(fmt.Sprintf("send magic link mail: %v", err))
		}
	} else if services.NewSettingsService().Bool(ctx, "auth.signup_enabled") {
		if err := services.NewMailService().Send("auth.no_account", services.VisitorLocale(ctx), email, map[string]string{
			"link": support.AppURL() + "/register",
		}); err != nil {
			facades.Log().Error(fmt.Sprintf("send no account mail: %v", err))
		}
	}

	support.FlashSuccess(ctx, "auth.magic_link_sent")
	return ctx.Response().Redirect(http.StatusFound, "/login")
}

// screenMailForm runs the checks the login and register forms share before
// any mail, in order: the honeypot, the fill time, the mail domain, the
// suppression list and the day's mail budget. It returns the answer to give
// instead (a redirect to back, the form's page), nil when the post passes.
func screenMailForm(ctx http.Context, email, back string) http.Response {
	sent := func() http.Response {
		support.FlashSuccess(ctx, "auth.magic_link_sent")
		return ctx.Response().Redirect(http.StatusFound, back)
	}
	refuse := func(key string) http.Response {
		support.FlashError(ctx, key)
		return ctx.Response().Redirect(http.StatusFound, back)
	}

	// A filled trap field is a bot: it is told the link went out, so it
	// learns nothing, and no mail is sent.
	if services.LoginHoneypotFilled(ctx) {
		facades.Log().Info(fmt.Sprintf("%s: honeypot filled by %s, no mail sent", back, support.ClientIP(ctx)))
		return sent()
	}
	if services.LoginPostedTooFast(ctx) {
		return refuse("auth.login.too_fast")
	}
	if !services.EmailDomainAcceptsMail(ctx, email) {
		support.FlashErrors(ctx, map[string]string{"email": "auth.login.domain_rejected"})
		return ctx.Response().Redirect(http.StatusFound, back)
	}
	// A suppressed address (it bounced before) gets no mail and spends no
	// budget; the visitor sees the usual answer.
	if services.NewMailSuppressionService().Suppressed(email) {
		return sent()
	}
	if !services.TakeLoginMail(ctx) {
		return refuse("auth.login.daily_cap")
	}

	return nil
}

// mailLoginLink mails an account its login link, in its own language
// (§4.5, M10-2).
func mailLoginLink(user *models.User) error {
	raw, err := services.NewAuthService().RequestMagicLink(user.Email)
	if err != nil {
		return err
	}

	return services.NewMailService().Send("auth.magic_link", user.Locale, user.Email, map[string]string{
		"link":    support.Link("/login/magic/", raw),
		"minutes": strconv.Itoa(services.LinkMinutes()),
	})
}

// ShowMagic is the page a magic link opens: it shows what the link does
// and uses it only when the visitor confirms (POST, CSRF-checked). Mail
// scanners that prefetch links no longer burn them, and a link someone
// else requested cannot sign a visitor into their account unnoticed.
func (r *AuthController) ShowMagic(ctx http.Context) http.Response {
	raw := ctx.Request().Route("token")
	purpose, email, ok := r.auth.PreviewMagicLink(raw)
	if !ok {
		support.SecurityWarning(ctx, "magic_link_invalid", "member")
		support.FlashServiceError(ctx, services.ErrInvalidLink)
		return ctx.Response().Redirect(http.StatusFound, "/login")
	}

	return RenderMagicConfirm(ctx, "/login/magic/"+raw, purpose, email)
}

// RenderMagicConfirm renders the confirm-before-use page of a magic link;
// the wording follows the link's purpose (login, signup or email_change).
func RenderMagicConfirm(ctx http.Context, action, purpose, email string) http.Response {
	p := views.NewPage(ctx)
	title, body, submit := "login_title", "login_body", "submit"
	switch purpose {
	case services.PurposeEmailChange:
		title, body, submit = "email_change_title", "email_change_body", "email_change_submit"
	case services.PurposeSignup:
		title, body, submit = "signup_title", "signup_body", "signup_submit"
	}
	data := views.MagicConfirmData{
		Action: action,
		Title:  p.T("auth.magic_confirm." + title),
		Body:   p.Tf("auth.magic_confirm."+body, map[string]string{"email": email}),
		Submit: p.T("auth.magic_confirm." + submit),
	}
	p.Title = data.Title
	ctx.Response().Header("Cache-Control", "no-store")

	return views.Render(ctx, http.StatusOK, views.MagicConfirm(p, data))
}

// ConsumeMagic logs the user in through a magic link (D1, I5) or confirms an email change (M5-1).
func (r *AuthController) ConsumeMagic(ctx http.Context) http.Response {
	raw := ctx.Request().Route("token")

	if r.auth.Purpose(raw) == services.PurposeEmailChange {
		actorID := uint(0)
		if user := support.SessionUser(ctx); user != nil {
			actorID = user.ID
		}

		if ctx.Request().Session().Get(support.ImpersonatorKey) != nil {
			support.FlashError(ctx, "auth.email_change.impersonating")
			return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
		}

		user, err := r.auth.ConsumeEmailChange(raw, actorID)
		if err != nil {
			support.FlashServiceError(ctx, err)
			return ctx.Response().Redirect(http.StatusFound, "/login")
		}
		// Sign out every other device: a session that requested the change
		// is the only one trusted with the new address.
		services.NewDeviceService().RevokeOthers(&user, services.CurrentDeviceID(ctx))

		support.FlashSuccess(ctx, "auth.email_change.changed")

		return ctx.Response().Redirect(http.StatusFound, "/settings/profile")
	}

	user, isNew, err := r.auth.ConsumeMagicLink(raw, services.VisitorLocale(ctx))
	if err != nil {
		if errors.Is(err, services.ErrInvalidLink) {
			support.SecurityWarning(ctx, "magic_link_invalid", "member")
		}
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, "/login")
	}
	if isNew {
		if err := services.Log(ctx, "user.registered", "user", &user.ID, nil, nil); err != nil {
			facades.Log().Error(fmt.Sprintf("activity log: %v", err))
		}
		// Registration made the team in its own transaction.
		if team := services.TeamOf(&user); team != nil {
			loggedTeam(ctx, team)
		}
	}

	// 2FA accounts pass a second factor before the session starts (I16,
	// M12-2) — even after the feature is switched off: the switch hides
	// enrolment, it never drops a factor an account already relies on.
	if user.TOTPConfirmedAt != nil {
		services.StartTwoFactorChallenge(ctx, "user", user.ID)
		return ctx.Response().Redirect(http.StatusFound, "/login/2fa")
	}

	support.LoginUser(ctx, user.ID)
	r.registerDevice(ctx, &user)

	if err := services.Log(ctx, "auth.login", "user", &user.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	// Route intent (M3-2): the invitation route consumes and clears it after auto-accept.
	if intent := loginIntent(ctx); intent != "" {
		return ctx.Response().Redirect(http.StatusFound, intent)
	}

	return ctx.Response().Redirect(http.StatusFound, "/dashboard")
}

// loginIntent returns the preserved post-login route (M3-2), empty when none.
func loginIntent(ctx http.Context) string {
	session := ctx.Request().Session()
	if session == nil {
		return ""
	}

	intent, _ := session.Get("login.intent").(string)
	if support.LocalPath(intent) {
		return intent
	}

	return ""
}

// Logout ends the member session (§6).
func (r *AuthController) Logout(ctx http.Context) http.Response {
	if user := support.User(ctx); user != nil {
		if err := services.Log(ctx, "auth.logout", "user", &user.ID, nil, nil); err != nil {
			facades.Log().Error(fmt.Sprintf("activity log: %v", err))
		}
	}

	// Logging out takes this device off the devices list.
	if user := support.User(ctx); user != nil && ctx.Request().Session().Get(support.ImpersonatorKey) == nil {
		if id := services.CurrentDeviceID(ctx); id > 0 {
			_, _ = services.NewDeviceService().Revoke(user, id)
		}
	}

	if err := ctx.Request().Session().Invalidate(); err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/dashboard")
	}

	return ctx.Response().Redirect(http.StatusFound, "/login")
}

// registerDevice records the sign-in as a device and alerts on a new kind
// of device (feature "devices"); a failure never blocks the sign-in.
func (r *AuthController) registerDevice(ctx http.Context, user *models.User) {
	if !services.FeatureEnabled(ctx, services.FeatureDevices) {
		return
	}
	if _, err := services.NewDeviceService().Register(ctx, user, true); err != nil {
		facades.Log().Error("register device: " + err.Error())
	}
}

// ShowOnboarding renders the one-time profile setup (D2).
func (r *AuthController) ShowOnboarding(ctx http.Context) http.Response {
	p := views.NewPage(ctx)
	p.Title = p.T("auth.onboarding.title")
	locale := "en"
	if user := support.User(ctx); user != nil && user.Locale != "" {
		locale = user.Locale
	}

	return views.Render(ctx, http.StatusOK, views.Onboarding(p, locale))
}

// CompleteOnboarding stores the name and locale chosen at first login (D2).
func (r *AuthController) CompleteOnboarding(ctx http.Context) http.Response {
	validator, err := ctx.Request().Validate(map[string]any{
		"name":  "required",
		"terms": "required",
	})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/onboarding")
	}

	if validator.Fails() {
		support.FlashErrors(ctx, support.FlattenErrors(validator.Errors().All()))
		return ctx.Response().Redirect(http.StatusFound, "/onboarding")
	}

	user := support.User(ctx)
	user.Name = strings.TrimSpace(ctx.Request().Input("name"))
	user.TermsAcceptedAt = carbon.NewDateTime(carbon.Now())

	if locale := ctx.Request().Input("locale"); support.IsAllowedLocale(locale) {
		user.Locale = locale
	}

	// Only the form's columns: the user was loaded at the start of the
	// request, and a full-row save would undo a suspension made meanwhile.
	if _, err := facades.Orm().Query().Model(&models.User{}).Where("id", user.ID).Update(map[string]any{
		"name": user.Name, "terms_accepted_at": user.TermsAcceptedAt, "locale": user.Locale,
	}); err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/onboarding")
	}

	if err := services.Log(ctx, "user.onboarding_completed", "user", &user.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	if !setUpTeam(ctx, user) {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/onboarding")
	}

	return ctx.Response().Redirect(http.StatusFound, "/dashboard")
}

// setUpTeam gives a newly set-up account its own team right away (D2);
// invitees are skipped and join by link instead (D3). False on a failure.
func setUpTeam(ctx http.Context, user *models.User) bool {
	team, err := services.NewTeamService().AutoCreateTeam(user)
	// A double submit races the first one to the team: it already exists.
	if err != nil && !errors.Is(err, services.ErrTeamLimitReached) {
		facades.Log().Error(fmt.Sprintf("auto-create team: %v", err))
		return false
	}
	if team != nil {
		loggedTeam(ctx, team)
	}

	return true
}

func loggedTeam(ctx http.Context, team *models.Team) {
	if err := services.Log(ctx, "team.create", "team", &team.ID, &team.ID, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
	support.FlashSuccess(ctx, "team.created")
}

// ShowTwoFactor renders the shared TOTP challenge for users and admins (§6, I16).
func (r *AuthController) ShowTwoFactor(ctx http.Context) http.Response {
	accountType, id, ok := support.TwoFactorChallenge(ctx)
	if !ok {
		return ctx.Response().Redirect(http.StatusFound, "/login")
	}
	account, ok := challengeAccount(accountType, id)
	if !ok {
		return ctx.Response().Redirect(http.StatusFound, "/login")
	}

	p := views.NewPage(ctx)
	p.Title = p.T("auth.two_factor.title")
	problem := p.FlashError
	p.FlashError = ""
	ctx.Response().Header("Cache-Control", "no-store")

	return views.Render(ctx, http.StatusOK, views.TwoFactorChallenge(p, problem, services.NewPasskeyService().Count(account) > 0))
}

// VerifyTwoFactor completes the pending login after a valid code (I16, M12-3).
func (r *AuthController) VerifyTwoFactor(ctx http.Context) http.Response {
	twoFactor := services.NewTwoFactorService()
	code := ctx.Request().Input("code")
	recovery := ctx.Request().Input("use_recovery") != ""
	method := "totp"
	if recovery {
		method = "recovery"
	}

	return ctx.Response().Redirect(http.StatusFound, r.completeChallenge(ctx, method, "auth.two_factor.invalid_code", func(account services.TwoFactorAccount) error {
		if recovery {
			return twoFactor.VerifyRecovery(account, code)
		}

		return twoFactor.Verify(account, code)
	}))
}

// PasskeyChallengeOptions hands the browser the passkey challenge of the
// pending login.
func (r *AuthController) PasskeyChallengeOptions(ctx http.Context) http.Response {
	accountType, id, ok := support.TwoFactorChallenge(ctx)
	if !ok {
		return passkeyJSONError(ctx, http.StatusUnauthorized, "auth.two_factor.too_many_attempts")
	}
	account, ok := challengeAccount(accountType, id)
	if !ok {
		return passkeyJSONError(ctx, http.StatusUnauthorized, "auth.two_factor.too_many_attempts")
	}

	options, state, err := services.NewPasskeyService().BeginLogin(account)
	if err != nil {
		return passkeyJSONError(ctx, http.StatusUnprocessableEntity, passkeyErrorKey(err))
	}
	ctx.Request().Session().Put(passkeyLoginKey, state)

	return passkeyOptionsResponse(ctx, options)
}

// VerifyPasskey completes the pending login with a signed passkey challenge;
// a failure counts like a wrong code.
func (r *AuthController) VerifyPasskey(ctx http.Context) http.Response {
	session := ctx.Request().Session()
	state, _ := session.Get(passkeyLoginKey).(string)
	session.Forget(passkeyLoginKey)
	response := []byte(ctx.Request().Input("credential"))

	location := r.completeChallenge(ctx, "passkey", services.ErrPasskeyFailed.Error(), func(account services.TwoFactorAccount) error {
		return services.NewPasskeyService().FinishLogin(account, state, response)
	})

	return ctx.Response().Json(http.StatusOK, http.Json{"redirect": location})
}

// completeChallenge runs a second-factor check for the pending login and
// returns where to go: the signed-in landing page, the challenge again
// (flashing failKey), or /login once the challenge is gone or burnt. Every
// failure is logged against the pending account, and so is the burn.
func (r *AuthController) completeChallenge(ctx http.Context, method, failKey string, verify func(services.TwoFactorAccount) error) string {
	accountType, id, ok := support.TwoFactorChallenge(ctx)
	if !ok {
		return "/login"
	}
	account, ok := challengeAccount(accountType, id)
	if !ok {
		return "/login"
	}

	if err := verify(account); err != nil {
		props := map[string]any{"method": method}
		if err := services.LogAs(ctx, accountType, &id, "auth.2fa_failed", accountType, &id, nil, props); err != nil {
			facades.Log().Error(fmt.Sprintf("activity log: %v", err))
		}
		if support.RecordTwoFactorFailure(ctx) {
			if err := services.LogAs(ctx, accountType, &id, "auth.2fa_locked", accountType, &id, nil, props); err != nil {
				facades.Log().Error(fmt.Sprintf("activity log: %v", err))
			}
			support.FlashError(ctx, "auth.two_factor.too_many_attempts")
		} else {
			support.FlashError(ctx, failKey)
		}

		return "/login/2fa"
	}
	support.ClearTwoFactorChallenge(ctx)

	if admin, ok := account.(*models.Admin); ok {
		support.LoginAdmin(ctx, admin.ID)
		if err := services.Log(ctx, "admin.login", "admin", &admin.ID, nil, nil); err != nil {
			facades.Log().Error(fmt.Sprintf("activity log: %v", err))
		}

		return "/admin/dashboard"
	}

	user := account.(*models.User)
	support.LoginUser(ctx, user.ID)
	r.registerDevice(ctx, user)
	if err := services.Log(ctx, "auth.login", "user", &user.ID, nil, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	if intent := loginIntent(ctx); intent != "" {
		return intent
	}

	return "/dashboard"
}

// challengeAccount loads the account behind the pending 2FA challenge.
func challengeAccount(accountType string, id uint) (services.TwoFactorAccount, bool) {
	if accountType == "admin" {
		var admin models.Admin
		if facades.Orm().Query().Where("id", id).FirstOrFail(&admin) != nil {
			return nil, false
		}

		return &admin, true
	}

	var user models.User
	if facades.Orm().Query().Where("id", id).FirstOrFail(&user) != nil {
		return nil, false
	}

	return &user, true
}

// renderLogin shows a magic-link form (member or admin). Flashes render
// inline: success switches the card to "check your inbox".
func renderLogin(ctx http.Context, action, prefix, turnstileSiteKey string) http.Response {
	p := views.NewPage(ctx)
	p.Title = p.T(prefix + ".title")
	data := views.LoginData{Action: action, Prefix: prefix, Sent: p.FlashSuccess, Problem: p.FlashError, TurnstileSiteKey: turnstileSiteKey, Minutes: services.LinkMinutes()}
	if action == "/login/magic-link" {
		data.Honeypot = services.LoginHoneypotField
		data.RegisterLink = services.NewSettingsService().Bool(ctx, "auth.signup_enabled")
	}
	p.FlashSuccess, p.FlashError = "", ""

	return views.Render(ctx, http.StatusOK, views.Login(p, data))
}

// RenderLogin is renderLogin for other packages (the admin login, which has
// no Turnstile: a wrong key must never lock admins out of the panel).
func RenderLogin(ctx http.Context, action, prefix string) http.Response {
	return renderLogin(ctx, action, prefix, "")
}
