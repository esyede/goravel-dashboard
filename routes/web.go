package routes

import (
	"fmt"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	"github.com/goravel/framework/facades"
	frameworkmiddleware "github.com/goravel/framework/http/middleware"

	app "goravel/app/http"
	"goravel/app/http/controllers"
	"goravel/app/http/middleware"
	"goravel/app/services"
	"goravel/app/support"
)

func Web() {
	// Branded error responses (M5-2).
	facades.Route().Fallback(func(ctx http.Context) http.Response {
		return app.NewInertiaError(ctx, http.StatusNotFound)
	})
	facades.Route().Recover(func(ctx http.Context, err any) {
		facades.Log().Error(fmt.Sprintf("recover: %v", err))
		_ = app.NewInertiaError(ctx, http.StatusInternalServerError).Render()
	})
	authController := controllers.NewAuthController()
	legalController := controllers.NewLegalController()
	localeController := controllers.NewLocaleController()
	teamController := controllers.NewTeamController()
	invitationController := controllers.NewInvitationController()
	projectController := controllers.NewProjectController()
	settingsController := controllers.NewSettingsController()
	notificationController := controllers.NewNotificationController()

	facades.Route().Get("/", func(ctx http.Context) http.Response {
		return ctx.Response().Redirect(http.StatusFound, "/dashboard")
	})

	facades.Route().Get(controllers.HealthPath, controllers.NewHealthController().Show)

	facades.Route().Get("/locale/{locale}", localeController.Switch)

	facades.Route().Get("/terms", legalController.Terms)
	facades.Route().Get("/privacy", legalController.Privacy)

	invitations := facades.Route().Middleware(middleware.Feature(services.FeatureInvitations))
	invitations.Get("/invitations/{token}", invitationController.Show)
	invitations.Post("/invitations/{token}/decline", invitationController.Decline)

	impersonationController := controllers.NewImpersonationController()
	facades.Route().Post("/impersonation/exit", impersonationController.Exit)

	facades.Route().Middleware(middleware.RedirectIfAuthenticated()).Get("/login", authController.ShowLogin)

	facades.Route().Middleware(middleware.RedirectIfAuthenticated(), frameworkmiddleware.Throttle("magic-link")).Post("/login/magic-link", authController.MagicLink)

	facades.Route().Get("/login/magic/{token}", authController.ConsumeMagic)

	facades.Route().Get("/login/2fa", authController.ShowTwoFactor)
	facades.Route().Post("/login/2fa", authController.VerifyTwoFactor)

	authenticated := facades.Route().Middleware(middleware.Authenticate())

	authenticated.Get("/onboarding", authController.ShowOnboarding)
	authenticated.Post("/onboarding", authController.CompleteOnboarding)
	authenticated.Post("/logout", authController.Logout)
	facades.Route().Middleware(middleware.Authenticate(), middleware.Feature(services.FeatureInvitations)).
		Post("/invitations/{token}/accept", invitationController.Accept)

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
	memberFeature(services.FeatureAccountDeletion).Delete("/settings/profile", settingsController.Destroy)
	memberFeature(services.FeatureDataExport).Get("/settings/export", settingsController.Export)
	// Every request mails the target address: same limits as the login link.
	memberFeature(services.FeatureEmailChange, frameworkmiddleware.Throttle("magic-link")).
		Post("/settings/email", settingsController.RequestEmailChange)
	member.Get("/settings/two-factor", settingsController.ShowTwoFactor)
	member.Post("/settings/two-factor/enable", settingsController.EnableTwoFactor)
	member.Post("/settings/two-factor/disable", settingsController.DisableTwoFactor)
	member.Post("/settings/two-factor/recovery-codes", settingsController.RegenerateRecoveryCodes)

	notifications := memberFeature(services.FeatureNotifications)
	notifications.Get("/notifications", notificationController.Index)
	notifications.Post("/notifications/read-all", notificationController.ReadAll)
	notifications.Post("/notifications/{notification}/read", notificationController.Read)

	team := facades.Route().Middleware(middleware.Authenticate(), middleware.NeedsOnboarding(), middleware.TeamAccess())
	// Feature-gated groups are built from a fresh router each time (never
	// derived from another group) so their middleware slices never alias.
	teamFeature := func(key string) route.Router {
		return facades.Route().Middleware(middleware.Authenticate(), middleware.NeedsOnboarding(), middleware.TeamAccess(), middleware.Feature(key))
	}

	team.Get("/teams/{team}/dashboard", teamController.Dashboard)
	team.Get("/teams/{team}/activity", teamController.Activity)
	team.Get("/teams/{team}/settings/general", teamController.SettingsGeneral)
	apiTokens := teamFeature(services.FeatureAPI)
	apiTokens.Get("/teams/{team}/settings/api", teamController.SettingsApi)
	apiTokens.Post("/teams/{team}/settings/api", teamController.StoreApiToken)
	apiTokens.Delete("/teams/{team}/settings/api/{token}", teamController.DestroyApiToken)
	team.Get("/teams/{team}/settings/members", teamController.Members)
	projects := teamFeature(services.FeatureProjects)
	projects.Get("/teams/{team}/projects", projectController.Index)
	projects.Get("/teams/{team}/projects/create", projectController.ShowCreate)
	projects.Post("/teams/{team}/projects/create", projectController.Store)
	projects.Get("/teams/{team}/projects/{project}", projectController.Show)
	projects.Get("/teams/{team}/projects/{project}/edit", projectController.ShowEdit)
	projects.Patch("/teams/{team}/projects/{project}", projectController.Update)
	projects.Delete("/teams/{team}/projects/{project}", projectController.Destroy)

	// Go-only UI prototype (templ + htmx + Alpine), same module and rules.
	htmxProjects := controllers.NewProjectHtmxController()
	projects.Get("/htmx/teams/{team}/projects", htmxProjects.Index)
	projects.Get("/htmx/teams/{team}/projects/create", htmxProjects.ShowCreate)
	projects.Post("/htmx/teams/{team}/projects/create", htmxProjects.Store)
	projects.Get("/htmx/teams/{team}/projects/{project}", htmxProjects.Show)
	projects.Get("/htmx/teams/{team}/projects/{project}/edit", htmxProjects.ShowEdit)
	projects.Patch("/htmx/teams/{team}/projects/{project}", htmxProjects.Update)
	projects.Delete("/htmx/teams/{team}/projects/{project}", htmxProjects.Destroy)
	team.Patch("/teams/{team}", teamController.Update)
	team.Patch("/teams/{team}/members/{user}", teamController.UpdateMember)
	team.Delete("/teams/{team}/members/{user}", teamController.DestroyMember)
	teamInvitations := teamFeature(services.FeatureInvitations)
	teamInvitations.Post("/teams/{team}/invitations", invitationController.Store)
	teamInvitations.Post("/teams/{team}/invitations/{invitation}/resend", invitationController.Resend)
	teamInvitations.Delete("/teams/{team}/invitations/{invitation}", invitationController.Destroy)
	team.Delete("/teams/{team}", teamController.Destroy)
}
