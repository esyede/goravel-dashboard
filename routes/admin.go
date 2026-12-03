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
	bannerController := admin.NewBannerController()
	newsController := admin.NewNewsController()
	billingController := admin.NewBillingController()
	channelController := admin.NewPaymentChannelController()
	backupController := admin.NewBackupController()

	// Guest-only admin auth (§6).
	facades.Route().Middleware(middleware.RedirectIfAuthenticated()).Get("/admin/login", authController.ShowLogin)
	facades.Route().Middleware(middleware.RedirectIfAuthenticated(), frameworkmiddleware.Throttle("magic-link")).Post("/admin/login/magic-link", authController.MagicLink)
	facades.Route().Get("/admin/login/magic/{token}", authController.ShowMagic)
	facades.Route().Post("/admin/login/magic/{token}", authController.ConsumeMagic)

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
	backups := facades.Route().Middleware(middleware.AuthenticateAdmin(), middleware.RequireAdminTwoFactor(), middleware.Feature(services.FeatureBackup))
	backups.Get("/admin/backups", backupController.Index)
	backups.Post("/admin/backups", backupController.Store)
	backups.Get("/admin/backups/{backup}/download", backupController.Download)
	backups.Delete("/admin/backups/{backup}", backupController.Destroy)
	kyc := facades.Route().Middleware(middleware.AuthenticateAdmin(), middleware.RequireAdminTwoFactor(), middleware.Feature(services.FeatureKYC))
	kyc.Get("/admin/kyc", kycController.Index)
	kyc.Get("/admin/kyc/{kyc}", kycController.Show)
	kyc.Get("/admin/kyc/{kyc}/files/{kind}", kycController.File)
	kyc.Post("/admin/kyc/{kyc}/approve", kycController.Approve)
	kyc.Post("/admin/kyc/{kyc}/reject", kycController.Reject)
	banners := facades.Route().Middleware(middleware.AuthenticateAdmin(), middleware.RequireAdminTwoFactor(), middleware.Feature(services.FeatureBanners))
	banners.Get("/admin/banners", bannerController.Index)
	banners.Get("/admin/banners/create", bannerController.Create)
	banners.Post("/admin/banners", bannerController.Store)
	banners.Get("/admin/banners/{banner}/edit", bannerController.Edit)
	banners.Get("/admin/banners/{banner}/image", bannerController.Image)
	banners.Patch("/admin/banners/{banner}", bannerController.Update)
	banners.Delete("/admin/banners/{banner}", bannerController.Destroy)
	news := facades.Route().Middleware(middleware.AuthenticateAdmin(), middleware.RequireAdminTwoFactor(), middleware.Feature(services.FeatureNews))
	news.Get("/admin/news", newsController.Index)
	news.Get("/admin/news/create", newsController.Create)
	news.Post("/admin/news", newsController.Store)
	news.Post("/admin/news/images", newsController.UploadImage)
	news.Get("/admin/news/{news}/edit", newsController.Edit)
	news.Patch("/admin/news/{news}", newsController.Update)
	news.Delete("/admin/news/{news}", newsController.Destroy)
	billing := facades.Route().Middleware(middleware.AuthenticateAdmin(), middleware.RequireAdminTwoFactor(), middleware.Feature(services.FeatureBilling))
	billing.Get("/admin/billing/plans", billingController.Plans)
	billing.Get("/admin/billing/plans/create", billingController.CreatePlan)
	billing.Post("/admin/billing/plans", billingController.StorePlan)
	billing.Get("/admin/billing/plans/{plan}/edit", billingController.EditPlan)
	billing.Patch("/admin/billing/plans/{plan}", billingController.UpdatePlan)
	billing.Get("/admin/billing/subscriptions", billingController.Subscriptions)
	billing.Post("/admin/billing/teams/{team}/grant", billingController.Grant)
	billing.Post("/admin/billing/teams/{team}/end", billingController.End)
	billing.Get("/admin/billing/invoices", billingController.Invoices)
	billing.Get("/admin/billing/channels", channelController.Index)
	billing.Get("/admin/billing/channels/create", channelController.Create)
	billing.Post("/admin/billing/channels", channelController.Store)
	billing.Post("/admin/billing/channels/import", channelController.Import)
	billing.Get("/admin/billing/channels/{channel}/edit", channelController.Edit)
	billing.Patch("/admin/billing/channels/{channel}", channelController.Update)
	billing.Patch("/admin/billing/channels/{channel}/toggle", channelController.Toggle)
	billing.Delete("/admin/billing/channels/{channel}", channelController.Destroy)
	panel.Get("/admin/features", featureController.Index)
	panel.Patch("/admin/features/{feature}", featureController.Update)
	panel.Get("/admin/features/{feature}/settings", featureController.Settings)
	panel.Patch("/admin/features/{feature}/settings", featureController.SaveSettings)
	panel.Post("/admin/features/{feature}/settings", featureController.SaveSettings) // no-JS form
	panel.Post("/admin/features/backup/test/{disk}", featureController.TestBackupDisk)
	panel.Get("/admin/features/billing/gateways/{gateway}", featureController.GatewaySettings)
	panel.Patch("/admin/features/billing/gateways/{gateway}", featureController.SaveGatewaySettings)
	panel.Post("/admin/features/billing/gateways/{gateway}", featureController.SaveGatewaySettings) // no-JS form
	panel.Post("/admin/features/billing/gateways/{gateway}/test", featureController.TestGateway)
	panel.Get("/admin/settings", settingsController.Index)
	panel.Patch("/admin/settings", settingsController.Update)
	panel.Get("/admin/settings/gdrive/connect", settingsController.GDriveConnect)
	panel.Post("/admin/settings/gdrive/verify", settingsController.GDriveVerify)
	panel.Post("/admin/settings/gdrive/disconnect", settingsController.GDriveDisconnect)
	panel.Post("/admin/settings/mail/test", settingsController.TestMail)
	panel.Get("/admin/settings/two-factor", settingsController.ShowTwoFactor)
	panelTwoFactor := facades.Route().Middleware(middleware.AuthenticateAdmin(), middleware.RequireAdminTwoFactor(), frameworkmiddleware.Throttle("two-factor"))
	panelTwoFactor.Post("/admin/settings/two-factor/enable", settingsController.EnableTwoFactor)
	panelTwoFactor.Post("/admin/settings/two-factor/disable", settingsController.DisableTwoFactor)
	panelTwoFactor.Post("/admin/settings/two-factor/recovery-codes", settingsController.RegenerateRecoveryCodes)
}
