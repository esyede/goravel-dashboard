package admin

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// FeatureController lets admins switch optional features on and off
// (services.Features). Changes apply immediately and are activity-logged.
type FeatureController struct {
	settings *services.SettingsService
}

func NewFeatureController() *FeatureController {
	return &FeatureController{
		settings: services.NewSettingsService(),
	}
}

func (r *FeatureController) Index(ctx http.Context) http.Response {
	p := views.NewAdminPage(ctx)
	p.Title = p.T("ui.admin.features")
	p.Subtitle = p.T("ui.features.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.T("ui.admin.settings"), Href: "/admin/settings"}, {Label: p.Title}}

	var groups []views.FeatureGroup
	for _, feature := range services.Features {
		row := views.FeatureRow{Key: feature.Key, Enabled: p.Feature(feature.Key), Compliance: feature.Compliance, HasSettings: len(feature.Settings) > 0}
		if n := len(groups); n > 0 && groups[n-1].Key == feature.Group {
			groups[n-1].Rows = append(groups[n-1].Rows, row)
			continue
		}
		groups = append(groups, views.FeatureGroup{Key: feature.Group, Rows: []views.FeatureRow{row}})
	}

	return views.Render(ctx, http.StatusOK, views.AdminFeatures(p, groups))
}

// Update switches one feature; "enabled=true" turns it on, anything else off.
func (r *FeatureController) Update(ctx http.Context) http.Response {
	key := ctx.Request().Route("feature")
	if !services.IsFeature(key) {
		return ctx.Response().String(http.StatusNotFound, "")
	}

	enabled := ctx.Request().Input("enabled") == "true"
	if errors := r.settings.Update(map[string]string{services.FeatureSettingKey(key): fmt.Sprint(enabled)}); len(errors) > 0 {
		return ctx.Response().String(http.StatusUnprocessableEntity, "")
	}

	if err := services.Log(ctx, "admin.feature_toggled", "", nil, nil, map[string]any{"feature": key, "enabled": enabled}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	message := "ui.features.disabled"
	if enabled {
		message = "ui.features.enabled"
	}

	if !views.IsHtmx(ctx) {
		support.FlashSuccess(ctx, message)
		return ctx.Response().Redirect(http.StatusSeeOther, "/admin/features")
	}

	// Fresh page context: the settings cache of this request predates the update.
	p := views.NewAdminPage(ctx)
	p.Features[key] = enabled
	trigger, _ := json.Marshal(map[string]any{"toast": map[string]string{"type": "success", "message": p.T(message)}})
	ctx.Response().Header("HX-Trigger", string(trigger))

	feature, _ := services.FeatureSpecOf(key)

	return views.Render(ctx, http.StatusOK, views.FeatureRowItem(p, views.FeatureRow{Key: key, Enabled: enabled, Compliance: feature.Compliance, HasSettings: len(feature.Settings) > 0}))
}

// settingsFeature resolves {feature} to one that has settings.
func (r *FeatureController) settingsFeature(ctx http.Context) (services.FeatureSpec, bool) {
	feature, ok := services.FeatureSpecOf(ctx.Request().Route("feature"))

	return feature, ok && len(feature.Settings) > 0
}

// Settings shows a feature's settings: the modal's content over htmx, a
// page otherwise.
func (r *FeatureController) Settings(ctx http.Context) http.Response {
	feature, ok := r.settingsFeature(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	return r.renderSettings(ctx, http.StatusOK, feature, nil, nil)
}

func (r *FeatureController) renderSettings(ctx http.Context, status int, feature services.FeatureSpec, posted, errs map[string]string) http.Response {
	p := views.NewAdminPage(ctx)
	data := views.FeatureSettingsData{
		Key: feature.Key, Fields: settingInputs(ctx, p, feature.Settings, posted, errs),
		Test: feature.Key == services.FeatureBilling,
	}
	if views.IsHtmx(ctx) {
		return views.Render(ctx, status, views.FeatureSettingsForm(p, data))
	}
	p.Title = p.Tf("ui.features.settings_title", map[string]string{"feature": p.T("ui.features.items." + feature.Key + ".name")})
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.T("ui.admin.features"), Href: "/admin/features"}, {Label: p.Title}}

	return views.Render(ctx, status, views.AdminFeatureSettingsPage(p, data))
}

// SaveSettings validates and stores a feature's settings; secrets are
// encrypted, fields set by the environment are skipped, and the change is
// activity-logged by key (never by value).
func (r *FeatureController) SaveSettings(ctx http.Context) http.Response {
	feature, ok := r.settingsFeature(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	values := readSettingInputs(ctx, feature.Settings)
	changed := changedSettingKeys(ctx, values)
	if errs := r.settings.Update(values); len(errs) > 0 {
		return r.renderSettings(ctx, http.StatusUnprocessableEntity, feature, values, errs)
	}

	if err := services.Log(ctx, "admin.feature_settings_changed", "", nil, nil, map[string]any{"feature": feature.Key, "keys": changed}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "ui.features.settings_saved")
	return ctx.Response().Redirect(http.StatusSeeOther, "/admin/features")
}

// Test checks a feature's connection with its saved settings (billing:
// TriPay's channel list, which needs the merchant API key).
func (r *FeatureController) Test(ctx http.Context) http.Response {
	key := ctx.Request().Route("feature")
	if key != services.FeatureBilling {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	p := views.NewAdminPage(ctx)
	count, err := services.NewTripay().Test()
	if err != nil {
		facades.Log().Warning(fmt.Sprintf("tripay connection test: %v", err))
		message := p.T("ui.features.test_failed")
		if errors.Is(err, services.ErrGatewayNotConfigured) {
			message = p.T("ui.features.test_not_configured")
		}
		return views.Render(ctx, http.StatusOK, views.TestResult(false, message))
	}

	return views.Render(ctx, http.StatusOK, views.TestResult(true, p.Tf("ui.features.test_ok", map[string]string{"count": fmt.Sprint(count)})))
}
