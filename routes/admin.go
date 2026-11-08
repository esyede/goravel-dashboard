package routes

import (
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	frameworkmiddleware "github.com/goravel/framework/http/middleware"

	"goravel/app/http/controllers/admin"
	"goravel/app/http/middleware"
)

// Admin registers the platform panel routes (§6, M6-2).
func Admin() {
	authController := admin.NewAuthController()
	dashboardController := admin.NewDashboardController()
	userController := admin.NewUserController()
	activityLogController := admin.NewActivityLogController()
	logController := admin.NewLogController()
	settingsController := admin.NewSettingsController()
	adminController := admin.NewAdminController()
	emailTemplateController := admin.NewEmailTemplateController()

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
	panel.Post("/admin/users/{user}/impersonate", userController.Impersonate)
	panel.Post("/admin/users/{user}/export", userController.ExportData)
	panel.Get("/admin/activity-logs", activityLogController.Index)
	panel.Get("/admin/logs", logController.Index)
	panel.Get("/admin/logs/{file}/download", logController.Download)
	panel.Get("/admin/logs/{file}", logController.Show)
	panel.Delete("/admin/logs/{file}", logController.Destroy)
	panel.Get("/admin/email-templates", emailTemplateController.Index)
	panel.Get("/admin/email-templates/{template}", emailTemplateController.Show)
	panel.Patch("/admin/email-templates/{template}", emailTemplateController.Update)
	panel.Post("/admin/email-templates/{template}/reset", emailTemplateController.Reset)
	panel.Post("/admin/email-templates/{template}/test", emailTemplateController.Test)
	panel.Get("/admin/settings", settingsController.Index)
	panel.Patch("/admin/settings", settingsController.Update)
	panel.Get("/admin/settings/two-factor", settingsController.ShowTwoFactor)
	panel.Post("/admin/settings/two-factor/enable", settingsController.EnableTwoFactor)
	panel.Post("/admin/settings/two-factor/disable", settingsController.DisableTwoFactor)
	panel.Post("/admin/settings/two-factor/recovery-codes", settingsController.RegenerateRecoveryCodes)
	panel.Get("/admin/admins", adminController.Index)
	panel.Post("/admin/admins", adminController.Store)
	panel.Patch("/admin/admins/{admin}", adminController.Update)
	panel.Post("/admin/admins/{admin}/deactivate", adminController.Deactivate)
}
