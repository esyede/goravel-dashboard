package routes

import (
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	frameworkmiddleware "github.com/goravel/framework/http/middleware"

	"goravel/app/http/controllers/admin"
	"goravel/app/http/middleware"
	"goravel/app/services"
)

// Admin registers the platform panel routes (§6, M6-2).
func Admin() {
	authController := admin.NewAuthController()
	dashboardController := admin.NewDashboardController()
	userController := admin.NewUserController()
	teamController := admin.NewTeamController()
	activityLogController := admin.NewActivityLogController()
	logController := admin.NewLogController()
	settingsController := admin.NewSettingsController()
	featureController := admin.NewFeatureController()
	kycController := admin.NewKYCController()

	// Guest-only admin auth (§6).
	facades.Route().Middleware(middleware.RedirectIfAuthenticated()).Get("/admin/login", authController.ShowLogin)
	facades.Route().Middleware(middleware.RedirectIfAuthenticated(), frameworkmiddleware.Throttle("magic-link")).Post("/admin/login/magic-link", authController.MagicLink)
	facades.Route().Get("/admin/login/magic/{token}", authController.ConsumeMagic)

	// Panel behind AuthenticateAdmin (§4.3); RequireAdminTwoFactor enforces I16.
	panel := facades.Route().Middleware(middleware.AuthenticateAdmin(), middleware.RequireAdminTwoFactor())

	panel.Get("/admin", func(ctx http.Context) http.Response {
		return ctx.Response().Redirect(http.StatusFound, "/admin/dashboard")
	})
	panel.Post("/admin/logout", authController.Logout)
	panel.Get("/admin/dashboard", dashboardController.Index)

	// User management (§6).
	panel.Get("/admin/users", userController.Index)
	panel.Get("/admin/users/export", userController.Export)
	panel.Get("/admin/users/{user}", userController.Show)
	panel.Patch("/admin/users/{user}", userController.Update)
	panel.Post("/admin/users/{user}/suspend", userController.Suspend)
	panel.Post("/admin/users/{user}/unsuspend", userController.Unsuspend)
	panel.Delete("/admin/users/{user}", userController.Destroy)
	facades.Route().Middleware(middleware.AuthenticateAdmin(), middleware.RequireAdminTwoFactor(), middleware.Feature(services.FeatureImpersonation)).
		Post("/admin/users/{user}/impersonate", userController.Impersonate)
	panel.Post("/admin/users/{user}/export", userController.ExportData)
	facades.Route().Middleware(middleware.AuthenticateAdmin(), middleware.RequireAdminTwoFactor(), middleware.Feature(services.FeatureDevices)).
		Post("/admin/users/{user}/devices/sign-out", userController.SignOutDevices)
	panel.Get("/admin/teams", teamController.Index)
	panel.Get("/admin/teams/options", teamController.Options)
	panel.Get("/admin/teams/{team}", teamController.Show)
	panel.Get("/admin/activity-logs", activityLogController.Index)
	logs := facades.Route().Middleware(middleware.AuthenticateAdmin(), middleware.RequireAdminTwoFactor(), middleware.Feature(services.FeatureLogViewer))
	logs.Get("/admin/logs", logController.Index)
	logs.Delete("/admin/logs", logController.DestroyMany)
	logs.Get("/admin/logs/{file}/download", logController.Download)
	logs.Get("/admin/logs/{file}", logController.Show)
	logs.Delete("/admin/logs/{file}", logController.Destroy)
	kyc := facades.Route().Middleware(middleware.AuthenticateAdmin(), middleware.RequireAdminTwoFactor(), middleware.Feature(services.FeatureKYC))
	kyc.Get("/admin/kyc", kycController.Index)
	kyc.Get("/admin/kyc/{kyc}", kycController.Show)
	kyc.Get("/admin/kyc/{kyc}/files/{kind}", kycController.File)
	kyc.Post("/admin/kyc/{kyc}/approve", kycController.Approve)
	kyc.Post("/admin/kyc/{kyc}/reject", kycController.Reject)
	panel.Get("/admin/features", featureController.Index)
	panel.Patch("/admin/features/{feature}", featureController.Update)
	panel.Get("/admin/settings", settingsController.Index)
	panel.Patch("/admin/settings", settingsController.Update)
	panel.Get("/admin/settings/two-factor", settingsController.ShowTwoFactor)
	panel.Post("/admin/settings/two-factor/enable", settingsController.EnableTwoFactor)
	panel.Post("/admin/settings/two-factor/disable", settingsController.DisableTwoFactor)
	panel.Post("/admin/settings/two-factor/recovery-codes", settingsController.RegenerateRecoveryCodes)
}
