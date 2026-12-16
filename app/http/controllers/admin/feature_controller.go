package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/a-h/templ"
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

func (r *FeatureController) Sidebar(ctx http.Context) http.Response {
	ctx.Response().Header("Cache-Control", "no-store")
	return views.Render(ctx, http.StatusOK, views.AdminSidebarItems(views.NewAdminPage(ctx)))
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
	ctx.Response().Header("HX-Trigger-After-Swap", "admin-features-changed")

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
	return r.renderSettingsWith(ctx, status, feature, posted, errs, nil)
}

// renderBackupSettings shows the Backup modal after a failed Google Drive
// connect: the pasted address stays, with the reason.
func (r *FeatureController) renderBackupSettings(ctx http.Context, status int, pasted, reason string) http.Response {
	feature, _ := services.FeatureSpecOf(services.FeatureBackup)

	return r.renderSettingsWith(ctx, status, feature, nil, nil, func(data *views.BackupSettingsData) {
		data.GDrive.URL, data.GDrive.Err = pasted, reason
		data.Disk.Value, data.Step = "gdrive", 2
	})
}

func (r *FeatureController) renderSettingsWith(ctx http.Context, status int, feature services.FeatureSpec, posted, errs map[string]string, backup func(*views.BackupSettingsData)) http.Response {
	p := views.NewAdminPage(ctx)
	title := p.Tf("ui.features.settings_title", map[string]string{"feature": p.T("ui.features.items." + feature.Key + ".name")})
	if feature.Key == services.FeatureBackup {
		data := backupSettingsData(ctx, p, feature, posted, errs)
		if backup != nil {
			backup(&data)
		}
		return r.renderModal(ctx, p, status, title, views.BackupSettingsForm(p, data))
	}

	data := views.FeatureSettingsData{Key: feature.Key, Fields: settingInputs(ctx, p, feature.Settings, posted, errs)}
	if feature.Key == services.FeatureBilling {
		for _, gateway := range services.PaymentGateways() {
			data.Gateways = append(data.Gateways, gatewayRow(gateway))
		}
	}

	return r.renderModal(ctx, p, status, title, views.FeatureSettingsForm(p, data))
}

// backupSettingsData fills the Backup wizard. It opens on the first step,
// or after a 422 on the first step with an error.
func backupSettingsData(ctx http.Context, p *views.Page, feature services.FeatureSpec, posted, errs map[string]string) views.BackupSettingsData {
	rest, s3, client := splitBackupFields(feature.Settings)
	var disk, keep []services.SettingField
	for _, field := range rest {
		if field.Key == "backup.disk" {
			disk = append(disk, field)
		} else {
			keep = append(keep, field)
		}
	}
	settings := services.NewSettingsService()
	id, _ := services.GDriveClient()
	data := views.BackupSettingsData{
		Disk:    settingInputs(ctx, p, disk, posted, errs)[0],
		Keep:    settingInputs(ctx, p, keep, posted, errs),
		S3:      settingInputs(ctx, p, s3, posted, errs),
		S3Ready: services.BackupS3Ready(),
		GDrive: &views.GDriveData{
			Connected: settings.String(ctx, "gdrive.refresh_token") != "",
			Folder:    services.GDriveFolderName(),
			HasClient: id != "",
			Client:    settingInputs(ctx, p, client, posted, errs),
		},
		Step: 1,
	}
	for step, fields := range [][]services.SettingField{disk, append(s3, client...), nil, keep} {
		if hasError(fields, errs) {
			data.Step = step + 1
			break
		}
	}

	return data
}

func hasError(fields []services.SettingField, errs map[string]string) bool {
	for _, field := range fields {
		if _, failed := errs[field.Key]; failed {
			return true
		}
	}

	return false
}

// splitBackupFields sorts the Backup fields into the ones every disk uses,
// the S3 bucket's and the Google Drive OAuth client's (each shown only
// while its disk is chosen).
func splitBackupFields(fields []services.SettingField) (rest, s3, client []services.SettingField) {
	for _, field := range fields {
		switch {
		case strings.HasPrefix(field.Key, "backup.s3_"):
			s3 = append(s3, field)
		case strings.HasPrefix(field.Key, "gdrive."):
			client = append(client, field)
		default:
			rest = append(rest, field)
		}
	}

	return rest, s3, client
}

// renderModal answers htmx with the modal's content, a page otherwise.
func (r *FeatureController) renderModal(ctx http.Context, p *views.Page, status int, title string, form templ.Component) http.Response {
	if views.IsHtmx(ctx) {
		return views.Render(ctx, status, form)
	}
	p.Title = title
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.T("ui.admin.features"), Href: "/admin/features"}, {Label: title}}

	return views.Render(ctx, status, views.AdminSettingsModalPage(p, form))
}

// gatewayRow describes a registered gateway for the admin pages.
func gatewayRow(gateway services.PaymentGateway) views.GatewayRow {
	return views.GatewayRow{
		Name: gateway.Name(), Label: gateway.Label(), Configured: gateway.Configured(), Mode: gateway.Mode(),
		Callback: services.GatewayCallbackURL(gateway.Name()), HasSettings: len(services.GatewaySettingFields(gateway)) > 0,
	}
}

// SaveSettings validates and stores a feature's settings; secrets are
// encrypted, fields set by the environment are skipped, and the change is
// activity-logged by key (never by value).
func (r *FeatureController) SaveSettings(ctx http.Context) http.Response {
	feature, ok := r.settingsFeature(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	fields := feature.Settings
	if feature.Key == services.FeatureBackup && ctx.Request().Input(views.SettingFormName("backup.disk")) != "s3" {
		// The S3 fields are hidden then; an unposted switch would read as off.
		rest, _, client := splitBackupFields(fields)
		fields = append(rest, client...)
	}
	values := readSettingInputs(ctx, fields)
	changed := changedSettingKeys(ctx, values)
	if errs := r.settings.Update(values); len(errs) > 0 {
		return r.renderSettings(ctx, http.StatusUnprocessableEntity, feature, values, errs)
	}
	r.logSettings(ctx, map[string]any{"feature": feature.Key, "keys": changed})

	support.FlashSuccess(ctx, "ui.features.settings_saved")
	return ctx.Response().Redirect(http.StatusSeeOther, "/admin/features")
}

// SaveGDriveClient saves only the Google OAuth client from the Backup
// wizard and shows the wizard again on the Google Drive settings, the rest
// of the form as filled in, so Connect works before the last step.
func (r *FeatureController) SaveGDriveClient(ctx http.Context) http.Response {
	feature, _ := services.FeatureSpecOf(services.FeatureBackup)
	_, _, client := splitBackupFields(feature.Settings)
	values := readSettingInputs(ctx, client)
	posted := readSettingInputs(ctx, feature.Settings)
	for key, value := range values {
		posted[key] = value
	}
	status := http.StatusOK
	changed := changedSettingKeys(ctx, values)
	errs := r.settings.Update(values)
	if len(errs) > 0 {
		status = http.StatusUnprocessableEntity
	} else {
		r.logSettings(ctx, map[string]any{"feature": feature.Key, "keys": changed})
	}

	return r.renderSettingsWith(ctx, status, feature, posted, errs, func(data *views.BackupSettingsData) {
		data.Disk.Value, data.Step = "gdrive", 2
		data.GDrive.ClientSaved = len(errs) == 0
	})
}

func (r *FeatureController) logSettings(ctx http.Context, props map[string]any) {
	if err := services.Log(ctx, "admin.feature_settings_changed", "", nil, nil, props); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
}

// settingsGateway resolves {gateway} to a registered gateway with fields.
func (r *FeatureController) settingsGateway(ctx http.Context) (services.PaymentGateway, []services.SettingField, bool) {
	gateway, ok := services.FindPaymentGateway(ctx.Request().Route("gateway"))
	if !ok {
		return nil, nil, false
	}
	fields := services.GatewaySettingFields(gateway)

	return gateway, fields, len(fields) > 0
}

// GatewaySettings shows one payment gateway's settings (from the Billing
// modal): whatever fields the gateway declares.
func (r *FeatureController) GatewaySettings(ctx http.Context) http.Response {
	gateway, fields, ok := r.settingsGateway(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	return r.renderGateway(ctx, http.StatusOK, gateway, fields, nil, nil)
}

func (r *FeatureController) renderGateway(ctx http.Context, status int, gateway services.PaymentGateway, fields []services.SettingField, posted, errs map[string]string) http.Response {
	p := views.NewAdminPage(ctx)
	_, tester := gateway.(services.GatewayTester)
	data := views.GatewaySettingsData{Gateway: gatewayRow(gateway), Fields: settingInputs(ctx, p, fields, posted, errs), Test: tester}
	title := p.Tf("ui.features.gateway_title", map[string]string{"gateway": gateway.Label()})

	return r.renderModal(ctx, p, status, title, views.GatewaySettingsForm(p, data))
}

// SaveGatewaySettings stores a gateway's settings (same rules as a
// feature's: secrets encrypted, environment wins, logged by key).
func (r *FeatureController) SaveGatewaySettings(ctx http.Context) http.Response {
	gateway, fields, ok := r.settingsGateway(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	values := readSettingInputs(ctx, fields)
	changed := changedSettingKeys(ctx, values)
	if errs := r.settings.Update(values); len(errs) > 0 {
		return r.renderGateway(ctx, http.StatusUnprocessableEntity, gateway, fields, values, errs)
	}
	r.logSettings(ctx, map[string]any{"feature": services.FeatureBilling, "gateway": gateway.Name(), "keys": changed})

	support.FlashSuccess(ctx, "ui.features.settings_saved")
	return ctx.Response().Redirect(http.StatusSeeOther, "/admin/features")
}

// TestBackupDisk tries a backup disk: this server's, the Backup modal's s3
// bucket (as filled in, saved or not) or the connected Google Drive.
func (r *FeatureController) TestBackupDisk(ctx http.Context) http.Response {
	disk := ctx.Request().Route("disk")
	if disk != "local" && disk != "s3" && disk != "gdrive" {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	var s3 map[string]string
	if disk == "s3" {
		feature, _ := services.FeatureSpecOf(services.FeatureBackup)
		_, fields, _ := splitBackupFields(feature.Settings)
		s3 = readSettingInputs(ctx, fields)
	}

	p := views.NewAdminPage(ctx)
	if err := services.TestBackupDisk(disk, s3); err != nil {
		if errors.Is(err, services.ErrBackupTestNotSet) {
			return views.Render(ctx, http.StatusOK, views.TestResult(false, p.T("ui.features.backup_test_not_set_"+disk)))
		}
		facades.Log().Warning(fmt.Sprintf("backup %s connection test: %v", disk, err))
		return views.Render(ctx, http.StatusOK, views.TestResult(false, p.Tf("ui.features.backup_test_failed", map[string]string{"reason": testReason(err)})))
	}

	return views.Render(ctx, http.StatusOK, views.TestResult(true, p.T("ui.features.backup_test_ok_"+disk)))
}

// testReason is an error short enough to show under a test button.
func testReason(err error) string {
	reason := []rune(strings.Join(strings.Fields(err.Error()), " "))
	if len(reason) > 240 {
		return string(reason[:240]) + "…"
	}

	return string(reason)
}

// TestGateway checks a gateway's saved credentials (GatewayTester).
func (r *FeatureController) TestGateway(ctx http.Context) http.Response {
	gateway, ok := services.FindPaymentGateway(ctx.Request().Route("gateway"))
	tester, canTest := gateway.(services.GatewayTester)
	if !ok || !canTest {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	p := views.NewAdminPage(ctx)
	if err := tester.Test(); err != nil {
		facades.Log().Warning(fmt.Sprintf("%s connection test: %v", gateway.Name(), err))
		message := p.Tf("ui.features.test_failed", map[string]string{"gateway": gateway.Label()})
		if errors.Is(err, services.ErrGatewayNotConfigured) {
			message = p.T("ui.features.test_not_configured")
		}
		return views.Render(ctx, http.StatusOK, views.TestResult(false, message))
	}

	return views.Render(ctx, http.StatusOK, views.TestResult(true, p.Tf("ui.features.test_ok", map[string]string{"gateway": gateway.Label()})))
}
