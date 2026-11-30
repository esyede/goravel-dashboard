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
		row := views.FeatureRow{Key: feature.Key, Enabled: p.Feature(feature.Key), Compliance: feature.Compliance}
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

	var compliance bool
	for _, feature := range services.Features {
		if feature.Key == key {
			compliance = feature.Compliance
		}
	}

	return views.Render(ctx, http.StatusOK, views.FeatureRowItem(p, views.FeatureRow{Key: key, Enabled: enabled, Compliance: compliance}))
}
