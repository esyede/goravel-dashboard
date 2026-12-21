package routes

import (
	"fmt"
	"runtime/debug"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	"github.com/goravel/framework/facades"
	frameworkmiddleware "github.com/goravel/framework/http/middleware"

	"goravel/app/http/controllers"
	"goravel/app/http/middleware"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

func Web() {
	// Branded error responses (M5-2).
	facades.Route().Fallback(func(ctx http.Context) http.Response {
		return views.RenderError(ctx, http.StatusNotFound)
	})
	facades.Route().Recover(func(ctx http.Context, err any) {
		// The stack and the request id lead from a user's report (the id is
		// in the response's X-Request-Id) to the line that panicked.
		facades.Log().Error(fmt.Sprintf("panic: %v | %s %s | id=%s\n%s",
			err, ctx.Request().Method(), ctx.Request().Path(), support.RequestID(ctx), debug.Stack()))
		_ = views.RenderError(ctx, http.StatusInternalServerError).Render()
	})
	authController := controllers.NewAuthController()
	legalController := controllers.NewLegalController()
	localeController := controllers.NewLocaleController()
	teamController := controllers.NewTeamController()
	invitationController := controllers.NewInvitationController()
	settingsController := controllers.NewSettingsController()
	notificationController := controllers.NewNotificationController()
	kycController := controllers.NewKYCController()
	deviceController := controllers.NewDeviceController()
	newsController := controllers.NewNewsController()
	billingController := controllers.NewBillingController()

	siteController := controllers.SiteController{}
	facades.Route().Get("/", siteController.Home)
	facades.Route().Get("/faq", siteController.FAQ)

	healthController := controllers.NewHealthController()
	facades.Route().Get(controllers.HealthPath, healthController.Show)
	facades.Route().Get(controllers.ReadyPath, healthController.Ready)
	facades.Route().Get(support.LiveReloadPath, controllers.LiveReload) // dev only: 404 unless air

	facades.Route().Get("/locale/{locale}", localeController.Switch)

	facades.Route().Get("/terms", legalController.Terms)
	facades.Route().Get("/privacy", legalController.Privacy)

	invitations := facades.Route().Middleware(middleware.Feature(services.FeatureInvitations))
	invitations.Get("/invitations/{token}", invitationController.Show)
	invitations.Post("/invitations/{token}/decline", invitationController.Decline)

	impersonationController := controllers.NewImpersonationController()
	facades.Route().Post("/impersonation/exit", impersonationController.Exit)

	facades.Route().Middleware(middleware.RedirectIfAuthenticated()).Get("/login", authController.ShowLogin)

	facades.Route().Middleware(middleware.RedirectIfAuthenticated(), middleware.Turnstile("/login"), frameworkmiddleware.Throttle("magic-link")).Post("/login/magic-link", authController.MagicLink)

	registrationController := controllers.NewRegistrationController()
	facades.Route().Middleware(middleware.RedirectIfAuthenticated()).Get("/register", registrationController.Show)
	facades.Route().Middleware(middleware.RedirectIfAuthenticated(), middleware.Turnstile("/register"), frameworkmiddleware.Throttle("signup")).Post("/register", registrationController.Store)

	facades.Route().Get("/login/magic/{token}", authController.ShowMagic)
	facades.Route().Post("/login/magic/{token}", authController.ConsumeMagic)

	facades.Route().Get("/login/2fa", authController.ShowTwoFactor)
	twoFactorLogin := facades.Route().Middleware(frameworkmiddleware.Throttle("two-factor-login"))
	twoFactorLogin.Post("/login/2fa", authController.VerifyTwoFactor)
	facades.Route().Post("/login/2fa/passkey/options", authController.PasskeyChallengeOptions)
	twoFactorLogin.Post("/login/2fa/passkey", authController.VerifyPasskey)

	authenticated := facades.Route().Middleware(middleware.Authenticate())

	authenticated.Get("/onboarding", authController.ShowOnboarding)
	authenticated.Post("/onboarding", authController.CompleteOnboarding)
	authenticated.Post("/logout", authController.Logout)
	invitee := facades.Route().Middleware(middleware.Authenticate(), middleware.Feature(services.FeatureInvitations))
	invitee.Post("/invitations/{token}/accept", invitationController.Accept)
	invitee.Get("/invitations/received/{invitation}", invitationController.ShowReceived)
	invitee.Post("/invitations/received/{invitation}/accept", invitationController.AcceptReceived)
	invitee.Post("/invitations/received/{invitation}/decline", invitationController.DeclineReceived)

	member := facades.Route().Middleware(middleware.Authenticate(), middleware.NeedsOnboarding())
	memberFeature := func(key string, extra ...http.Middleware) route.Router {
		chain := []http.Middleware{middleware.Authenticate(), middleware.NeedsOnboarding(), middleware.Feature(key)}
		return facades.Route().Middleware(append(chain, extra...)...)
	}

	member.Get("/dashboard", func(ctx http.Context) http.Response {
		team := services.NewTeamService().ResolveCurrentTeam(support.User(ctx))
		if team == nil {
			return ctx.Response().Redirect(http.StatusFound, "/teams/create")
		}

		return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/teams/%d/dashboard", team.ID))
	})

	member.Get("/teams/create", teamController.ShowCreate)
	member.Post("/teams", teamController.Store)

	member.Get("/settings/profile", settingsController.ShowProfile)
	member.Patch("/settings/profile", settingsController.UpdateProfile)
	memberFeature(services.FeatureAccountDeletion, middleware.NotImpersonating("", "settings.profile.delete_impersonating")).Delete("/settings/profile", settingsController.Destroy)
	memberFeature(services.FeatureDataExport).Get("/settings/export", settingsController.Export)
	// Every request mails the target address: same limits as the login link.
	// The 2FA code it may ask for is capped per session too (the email
	// bucket is the new address, which the requester picks).
	memberFeature(services.FeatureEmailChange, frameworkmiddleware.Throttle("magic-link"), frameworkmiddleware.Throttle("two-factor")).
		Post("/settings/email", settingsController.RequestEmailChange)
	member.Get("/settings/two-factor", settingsController.ShowTwoFactor)
	ownFactors := middleware.NotImpersonating("/settings/two-factor", "settings.two_factor.impersonating")
	twoFactor := facades.Route().Middleware(middleware.Authenticate(), middleware.NeedsOnboarding(), ownFactors, frameworkmiddleware.Throttle("two-factor"))
	twoFactor.Post("/settings/two-factor/enable", settingsController.EnableTwoFactor)
	twoFactor.Post("/settings/two-factor/disable", settingsController.DisableTwoFactor)
	twoFactor.Post("/settings/two-factor/recovery-codes", settingsController.RegenerateRecoveryCodes)
	twoFactor.Post("/settings/two-factor/passkeys/options", settingsController.PasskeyOptions)
	twoFactor.Post("/settings/two-factor/passkeys", settingsController.StorePasskey)
	facades.Route().Middleware(middleware.Authenticate(), middleware.NeedsOnboarding(), ownFactors).
		Post("/settings/two-factor/passkeys/{id}/delete", settingsController.DestroyPasskey)

	devices := memberFeature(services.FeatureDevices)
	devices.Get("/settings/devices", deviceController.Index)
	devices.Delete("/settings/devices/{device}", deviceController.Destroy)
	devices.Post("/settings/devices/sign-out-others", deviceController.DestroyOthers)
	// "This wasn't me" from the new-device email: no sign-in needed (the
	// owner may be locked out); GET only shows a confirmation.
	deviceLink := facades.Route().Middleware(middleware.Feature(services.FeatureDevices), frameworkmiddleware.Throttle("device-revoke"))
	deviceLink.Get("/devices/revoke/{token}", deviceController.ShowRevoke)
	deviceLink.Post("/devices/revoke/{token}", deviceController.Revoke)

	kyc := memberFeature(services.FeatureKYC)
	kyc.Get("/settings/kyc", kycController.Show)
	kyc.Post("/settings/kyc", kycController.Store)

	news := memberFeature(services.FeatureNews)
	news.Get("/news", newsController.Index)
	news.Get("/news/{news}", newsController.Show)
	// Editor images: signed-in members and admins both read them (articles
	// and the admin form), so only the feature gates them; names are random.
	facades.Route().Middleware(middleware.Feature(services.FeatureNews)).Get(services.NewsImagePath+"{file}", newsController.NewsImage)
	memberFeature(services.FeatureBanners).Get("/banners/{banner}/image", newsController.BannerImage)

	notifications := memberFeature(services.FeatureNotifications)
	notifications.Get("/notifications", notificationController.Index)
	notifications.Post("/notifications/read-all", notificationController.ReadAll)
	notifications.Post("/notifications/{notification}/read", notificationController.Read)

	team := facades.Route().Middleware(middleware.Authenticate(), middleware.NeedsOnboarding(), middleware.TeamAccess())
	// Feature-gated groups are built from a fresh router each time (never
	// derived from another group) so their middleware slices never alias.
	// The team must also be entitled to it (D24): 403 for this team only.
	teamFeature := func(key string) route.Router {
		return facades.Route().Middleware(middleware.Authenticate(), middleware.NeedsOnboarding(), middleware.TeamAccess(), middleware.Feature(key), middleware.TeamCapability(key))
	}

	team.Get("/teams/{team}/dashboard", teamController.Dashboard)
	team.Get("/teams/{team}/activity", teamController.Activity)
	team.Get("/teams/{team}/members/options", teamController.MemberOptions)
	team.Get("/teams/{team}/settings/general", teamController.SettingsGeneral)
	apiTokens := teamFeature(services.FeatureAPI)
	apiTokens.Get("/teams/{team}/settings/api", teamController.SettingsApi)
	apiTokens.Get("/teams/{team}/settings/api/docs", teamController.ApiDocumentation)
	// A token outlives an impersonation and acts as the user: an admin
	// viewing as them cannot mint one (I10).
	apiTokens.Middleware(middleware.NotImpersonating("", "team.api.impersonating")).Post("/teams/{team}/settings/api", teamController.StoreApiToken)
	apiTokens.Delete("/teams/{team}/settings/api/{token}", teamController.DestroyApiToken)
	team.Get("/teams/{team}/settings/members", teamController.Members)
	team.Patch("/teams/{team}", teamController.Update)
	team.Patch("/teams/{team}/members/{user}", teamController.UpdateMember)
	team.Delete("/teams/{team}/members/{user}", teamController.DestroyMember)
	teamInvitations := teamFeature(services.FeatureInvitations)
	teamInvitations.Post("/teams/{team}/invitations", invitationController.Store)
	teamInvitations.Post("/teams/{team}/invitations/{invitation}/resend", invitationController.Resend)
	teamInvitations.Delete("/teams/{team}/invitations/{invitation}", invitationController.Destroy)
	team.Delete("/teams/{team}", teamController.Destroy)

	// Applications: the team's catalog, then each app behind TeamApp (404
	// unless the admin offers it, the plan allows it and the team switched
	// it on).
	appCatalogController := controllers.NewAppCatalogController()
	team.Get("/teams/{team}/apps", appCatalogController.Index)
	team.Post("/teams/{team}/apps/{app}", appCatalogController.Store)
	team.Delete("/teams/{team}/apps/{app}", appCatalogController.Destroy)
	teamApp := func(key string) route.Router {
		return facades.Route().Middleware(middleware.Authenticate(), middleware.NeedsOnboarding(), middleware.TeamAccess(), middleware.TeamApp(key))
	}

	noteController := controllers.NewNoteController()
	notes := teamApp(services.AppNotes)
	notes.Get("/teams/{team}/notes", noteController.Index)
	notes.Get("/teams/{team}/notes/create", noteController.Create)
	notes.Post("/teams/{team}/notes", noteController.Store)
	notes.Get("/teams/{team}/notes/{note}", noteController.Show)
	notes.Get("/teams/{team}/notes/{note}/edit", noteController.Edit)
	notes.Patch("/teams/{team}/notes/{note}", noteController.Update)
	notes.Delete("/teams/{team}/notes/{note}", noteController.Destroy)
	notes.Post("/teams/{team}/notes/{note}/pin", noteController.Pin)
	notes.Delete("/teams/{team}/notes/{note}/pin", noteController.Pin)

	taskController := controllers.NewTaskController()
	tasks := teamApp(services.AppTasks)
	tasks.Get("/teams/{team}/tasks", taskController.Index)
	tasks.Post("/teams/{team}/tasks", taskController.Store)
	tasks.Get("/teams/{team}/tasks/{task}/edit", taskController.Edit)
	tasks.Patch("/teams/{team}/tasks/{task}", taskController.Update)
	tasks.Delete("/teams/{team}/tasks/{task}", taskController.Destroy)
	tasks.Post("/teams/{team}/tasks/{task}/completion", taskController.Complete)
	tasks.Delete("/teams/{team}/tasks/{task}/completion", taskController.Reopen)

	reminderController := controllers.NewReminderController()
	reminders := teamApp(services.AppReminders)
	reminders.Get("/teams/{team}/reminders", reminderController.Index)
	reminders.Post("/teams/{team}/reminders", reminderController.Store)
	reminders.Get("/teams/{team}/reminders/{reminder}/edit", reminderController.Edit)
	reminders.Patch("/teams/{team}/reminders/{reminder}", reminderController.Update)
	reminders.Delete("/teams/{team}/reminders/{reminder}", reminderController.Destroy)

	// Billing (D25, owner only — checked in the controller and services).
	billing := facades.Route().Middleware(middleware.Authenticate(), middleware.NeedsOnboarding(), middleware.TeamAccess(), middleware.Feature(services.FeatureBilling))
	billing.Get("/teams/{team}/billing", billingController.Show)
	billing.Middleware(frameworkmiddleware.Throttle("billing")).Post("/teams/{team}/billing/trial", billingController.Trial)
	billing.Middleware(frameworkmiddleware.Throttle("billing")).Post("/teams/{team}/billing/checkout", billingController.Checkout)
	billing.Post("/teams/{team}/billing/cancel", billingController.Cancel)
	billing.Post("/teams/{team}/billing/resume", billingController.Resume)
	billing.Get("/teams/{team}/billing/invoices/{invoice}", billingController.Invoice)
	billing.Middleware(frameworkmiddleware.Throttle("billing")).Post("/teams/{team}/billing/invoices/{invoice}/pay", billingController.Pay)
	billing.Post("/teams/{team}/billing/invoices/{invoice}/cancel", billingController.CancelInvoice)
	// Payment gateway callbacks (/api/webhooks/{gateway}): never
	// feature-gated (a payment that arrives after billing was switched off
	// must still be recorded); signed by the gateway, no session.
	facades.Route().Middleware(frameworkmiddleware.Throttle("webhooks")).Post(services.GatewayCallbackPath("{gateway}"), billingController.GatewayCallback)
}
