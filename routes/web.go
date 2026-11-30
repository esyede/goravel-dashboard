package routes

import (
	"fmt"

	"github.com/goravel/framework/contracts/http"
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

	facades.Route().Get("/invitations/{token}", invitationController.Show)
	facades.Route().Post("/invitations/{token}/decline", invitationController.Decline)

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
	authenticated.Post("/invitations/{token}/accept", invitationController.Accept)

	member := facades.Route().Middleware(middleware.Authenticate(), middleware.NeedsOnboarding())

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
	member.Delete("/settings/profile", settingsController.Destroy)
	member.Get("/settings/export", settingsController.Export)
	// Every request mails the target address: same limits as the login link.
	facades.Route().Middleware(middleware.Authenticate(), middleware.NeedsOnboarding(), frameworkmiddleware.Throttle("magic-link")).
		Post("/settings/email", settingsController.RequestEmailChange)
	member.Get("/settings/two-factor", settingsController.ShowTwoFactor)
	member.Post("/settings/two-factor/enable", settingsController.EnableTwoFactor)
	member.Post("/settings/two-factor/disable", settingsController.DisableTwoFactor)
	member.Post("/settings/two-factor/recovery-codes", settingsController.RegenerateRecoveryCodes)

	member.Get("/notifications", notificationController.Index)
	member.Post("/notifications/read-all", notificationController.ReadAll)
	member.Post("/notifications/{notification}/read", notificationController.Read)

	team := facades.Route().Middleware(middleware.Authenticate(), middleware.NeedsOnboarding(), middleware.TeamAccess())

	team.Get("/teams/{team}/dashboard", teamController.Dashboard)
	team.Get("/teams/{team}/activity", teamController.Activity)
	team.Get("/teams/{team}/settings/general", teamController.SettingsGeneral)
	team.Get("/teams/{team}/settings/api", teamController.SettingsApi)
	team.Post("/teams/{team}/settings/api", teamController.StoreApiToken)
	team.Delete("/teams/{team}/settings/api/{token}", teamController.DestroyApiToken)
	team.Get("/teams/{team}/settings/members", teamController.Members)
	team.Get("/teams/{team}/projects", projectController.Index)
	team.Get("/teams/{team}/projects/create", projectController.ShowCreate)
	team.Post("/teams/{team}/projects/create", projectController.Store)
	team.Get("/teams/{team}/projects/{project}", projectController.Show)
	team.Get("/teams/{team}/projects/{project}/edit", projectController.ShowEdit)
	team.Patch("/teams/{team}/projects/{project}", projectController.Update)
	team.Delete("/teams/{team}/projects/{project}", projectController.Destroy)

	// Go-only UI prototype (templ + htmx + Alpine), same module and rules.
	htmxProjects := controllers.NewProjectHtmxController()
	team.Get("/htmx/teams/{team}/projects", htmxProjects.Index)
	team.Get("/htmx/teams/{team}/projects/create", htmxProjects.ShowCreate)
	team.Post("/htmx/teams/{team}/projects/create", htmxProjects.Store)
	team.Get("/htmx/teams/{team}/projects/{project}", htmxProjects.Show)
	team.Get("/htmx/teams/{team}/projects/{project}/edit", htmxProjects.ShowEdit)
	team.Patch("/htmx/teams/{team}/projects/{project}", htmxProjects.Update)
	team.Delete("/htmx/teams/{team}/projects/{project}", htmxProjects.Destroy)
	team.Patch("/teams/{team}", teamController.Update)
	team.Patch("/teams/{team}/members/{user}", teamController.UpdateMember)
	team.Delete("/teams/{team}/members/{user}", teamController.DestroyMember)
	team.Post("/teams/{team}/invitations", invitationController.Store)
	team.Post("/teams/{team}/invitations/{invitation}/resend", invitationController.Resend)
	team.Delete("/teams/{team}/invitations/{invitation}", invitationController.Destroy)
	team.Delete("/teams/{team}", teamController.Destroy)
}
