package services

import (
	"encoding/json"
	"net/mail"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/support"
)

// settingsCacheKey stores the per-request settings map on the context (I12).
const settingsCacheKey = "settings.cache"

// settingSpec describes one whitelisted setting key (I12).
type settingSpec struct {
	Kind    string // "string" | "bool"
	Group   string
	Default string
}

// settingSpecs is the strict I12 whitelist; unknown keys are rejected.
var settingSpecs = map[string]settingSpec{
	"app.name":                    {"string", "app", ""},
	"app.support_email":           {"string", "app", ""},
	"app.default_locale":          {"string", "app", "en"},
	"auth.signup_enabled":         {"bool", "access", "true"},
	"app.maintenance":             {"bool", "maintenance", "false"},
	"security.two_factor_enabled": {"bool", "security", "false"},
	"security.require_admin_2fa":  {"bool", "security", "false"},
}

type SettingsService struct {
}

func NewSettingsService() *SettingsService {
	return &SettingsService{}
}

// All returns every whitelisted setting merged with defaults, cached per request (I12).
func (r *SettingsService) All(ctx http.Context) map[string]string {
	if ctx != nil {
		if cached, ok := ctx.Value(settingsCacheKey).(map[string]string); ok {
			return cached
		}
	}

	values := map[string]string{}
	for key := range settingSpecs {
		values[key] = r.Default(key)
	}

	var rows []models.Setting
	if err := facades.Orm().Query().Get(&rows); err == nil {
		for _, row := range rows {
			if _, ok := settingSpecs[row.Key]; !ok {
				continue // unknown rows never surface (I12)
			}
			values[row.Key] = decodeSettingValue(row.Value)
		}
	}

	if ctx != nil {
		ctx.WithValue(settingsCacheKey, values)
	}

	return values
}

// String returns one setting value (or its default) as a string.
func (r *SettingsService) String(ctx http.Context, key string) string {
	return r.All(ctx)[key]
}

// Bool returns one setting value as a boolean (I12 typed getter).
func (r *SettingsService) Bool(ctx http.Context, key string) bool {
	return r.String(ctx, key) == "true"
}

// Default resolves the fallback used when the row is missing (D10).
func (r *SettingsService) Default(key string) string {
	switch key {
	case "app.name":
		return facades.Config().GetString("app.name")
	case "app.default_locale":
		return facades.Config().GetString("app.locale")
	case "auth.signup_enabled":
		return "true"
	default:
		return settingSpecs[key].Default
	}
}

// Update validates and upserts whitelisted settings (I12). It returns one
// error lang key per rejected field; an empty map means every value was stored.
func (r *SettingsService) Update(values map[string]string) map[string]string {
	errors := map[string]string{}
	safe := map[string]string{}

	for key, value := range values {
		if _, ok := settingSpecs[key]; !ok {
			errors[key] = "admin.settings.errors.unknown_key"
			continue
		}
		value = strings.TrimSpace(value)
		if message := validateSetting(key, value); message != "" {
			errors[key] = message
			continue
		}
		safe[key] = value
	}

	if len(errors) > 0 {
		return errors
	}

	for key, value := range safe {
		encoded, err := json.Marshal(value)
		if err != nil {
			errors[key] = "app.errors.server"
			continue
		}

		var row models.Setting
		if err := facades.Orm().Query().Where("key", key).FirstOrFail(&row); err == nil {
			row.Value = models.JSON(encoded)
			if err := facades.Orm().Query().Save(&row); err != nil {
				errors[key] = "app.errors.server"
			}
			continue
		}

		row = models.Setting{Key: key, Value: models.JSON(encoded), Group: settingSpecs[key].Group}
		if err := facades.Orm().Query().Create(&row); err != nil {
			errors[key] = "app.errors.server"
		}
	}

	return errors
}

// validateSetting enforces the I12 types; returns an error lang key or "".
func validateSetting(key, value string) string {
	if settingSpecs[key].Kind == "bool" {
		if value != "true" && value != "false" {
			return "admin.settings.errors.invalid"
		}

		return ""
	}

	switch key {
	case "app.name":
		if value == "" {
			return "admin.settings.errors.name_required"
		}
		if len(value) > 255 {
			return "admin.settings.errors.name_too_long"
		}
	case "app.support_email":
		if value != "" {
			if _, err := mail.ParseAddress(value); err != nil {
				return "admin.settings.errors.support_email_invalid"
			}
		}
	case "app.default_locale":
		if !support.IsAllowedLocale(value) {
			return "admin.settings.errors.default_locale_invalid"
		}
	}

	return ""
}

// decodeSettingValue reads a JSON string scalar back into plain text.
func decodeSettingValue(raw models.JSON) string {
	var text string
	if err := json.Unmarshal([]byte(raw), &text); err != nil {
		return strings.Trim(string(raw), `"`)
	}

	return text
}

// TwoFactorEnabled reports whether the 2FA feature is switched on at all —
// it ships disabled and hidden until an admin turns it on (default off).
func TwoFactorEnabled(ctx http.Context) bool {
	return NewSettingsService().Bool(ctx, "security.two_factor_enabled")
}
