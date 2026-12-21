package admin

import (
	"encoding/json"
	"fmt"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// ApplicationController offers applications to teams or withdraws them
// (services.Apps), and edits their defaults. Withdrawing hides an app from
// every team at once; its data and the teams' choices are kept for when it
// is offered again.
type ApplicationController struct {
	settings *services.SettingsService
}

func NewApplicationController() *ApplicationController {
	return &ApplicationController{settings: services.NewSettingsService()}
}

func applicationRow(app services.AppSpec, offered bool) views.ApplicationRow {
	return views.ApplicationRow{
		Key: app.Key, Icon: app.Icon, Offered: offered, HasSettings: len(app.Settings) > 0,
		Teams: int(services.TeamsUsingApp(app.Key)),
	}
}

func (r *ApplicationController) Index(ctx http.Context) http.Response {
	p := views.NewAdminPage(ctx)
	p.Title = p.T("ui.admin.applications")
	p.Subtitle = p.T("apps.admin.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.T("ui.admin.settings"), Href: "/admin/settings"}, {Label: p.Title}}

	rows := make([]views.ApplicationRow, 0, len(services.Apps))
	for _, app := range services.Apps {
		rows = append(rows, applicationRow(app, services.AppOffered(ctx, app.Key)))
	}

	return views.Render(ctx, http.StatusOK, views.AdminApplications(p, rows))
}

// Update offers the app ("enabled=true") or withdraws it.
func (r *ApplicationController) Update(ctx http.Context) http.Response {
	app, ok := services.AppSpecOf(ctx.Request().Route("app"))
	if !ok {
		return ctx.Response().String(http.StatusNotFound, "")
	}

	offered := ctx.Request().Input("enabled") == "true"
	if errs := r.settings.Update(map[string]string{services.AppSettingKey(app.Key): fmt.Sprint(offered)}); len(errs) > 0 {
		return ctx.Response().String(http.StatusUnprocessableEntity, "")
	}
	if err := services.Log(ctx, "admin.application_toggled", "", nil, nil, map[string]any{"app": app.Key, "enabled": offered}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	message := "apps.admin.withdrawn"
	if offered {
		message = "apps.admin.offered"
	}
	if !views.IsHtmx(ctx) {
		support.FlashSuccess(ctx, message)
		return ctx.Response().Redirect(http.StatusSeeOther, "/admin/applications")
	}

	p := views.NewAdminPage(ctx)
	trigger, _ := json.Marshal(map[string]any{"toast": map[string]string{"type": "success", "message": p.T(message)}})
	ctx.Response().Header("HX-Trigger", string(trigger))

	return views.Render(ctx, http.StatusOK, views.ApplicationRowItem(p, applicationRow(app, offered)))
}

// settingsApp resolves {app} to one that has settings.
func (r *ApplicationController) settingsApp(ctx http.Context) (services.AppSpec, bool) {
	app, ok := services.AppSpecOf(ctx.Request().Route("app"))

	return app, ok && len(app.Settings) > 0
}

// Settings shows an app's defaults: the modal's content over htmx, a page
// otherwise.
func (r *ApplicationController) Settings(ctx http.Context) http.Response {
	app, ok := r.settingsApp(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	return r.renderSettings(ctx, http.StatusOK, app, nil, nil)
}

func (r *ApplicationController) renderSettings(ctx http.Context, status int, app services.AppSpec, posted, errs map[string]string) http.Response {
	p := views.NewAdminPage(ctx)
	form := views.ApplicationSettingsForm(p, views.ApplicationSettingsData{Key: app.Key, Fields: settingInputs(ctx, p, app.Settings, posted, errs)})
	if views.IsHtmx(ctx) {
		return views.Render(ctx, status, form)
	}
	p.Title = p.Tf("ui.features.settings_title", map[string]string{"feature": p.T("apps." + app.Key + ".name")})
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.T("ui.admin.applications"), Href: "/admin/applications"}, {Label: p.Title}}

	return views.Render(ctx, status, views.AdminSettingsModalPage(p, form))
}

// SaveSettings validates and stores an app's defaults, logged by key.
func (r *ApplicationController) SaveSettings(ctx http.Context) http.Response {
	app, ok := r.settingsApp(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	values := readSettingInputs(ctx, app.Settings)
	changed := changedSettingKeys(ctx, values)
	if errs := r.settings.Update(values); len(errs) > 0 {
		return r.renderSettings(ctx, http.StatusUnprocessableEntity, app, values, errs)
	}
	if err := services.Log(ctx, "admin.application_settings_changed", "", nil, nil, map[string]any{"app": app.Key, "keys": changed}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "apps.admin.settings_saved")
	return ctx.Response().Redirect(http.StatusSeeOther, "/admin/applications")
}
