package services

import (
	"encoding/json"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/support"
)

// settingsCacheKey stores the per-request settings map on the context (I12).
const settingsCacheKey = "settings.cache"

// settingsStoreKey holds the settings rows in the Goravel cache store between
// requests; Update forgets it. With several web replicas on the per-process
// memory store, a change reaches the other replicas within settings.cache_ttl.
const settingsStoreKey = "settings.rows"

// settingSpec describes one whitelisted setting key (I12).
type settingSpec struct {
	Kind    string // "string" | "bool" | "int"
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
	// Per-team limit on invited seats (members besides the owner plus open
	// invitations).
	"limits.team_invites": {"int", "limits", "5"},
	// Signed-in devices per member account; 0 means unlimited (the least
	// recently used device is signed out when a new one goes over).
	"limits.devices": {"int", "limits", "0"},
	// Billing (D25): free trial length (0 = no trial), days a lapsed paid
	// plan keeps working, and how many days before the end the renewal
	// invoice is issued.
	"billing.trial_days":   {"int", "billing", "14"},
	"billing.grace_days":   {"int", "billing", "3"},
	"billing.renewal_days": {"int", "billing", "7"},
}

// settingRanges bounds the "int" settings (inclusive).
var settingRanges = map[string][2]int{
	"limits.team_invites":  {1, 1000},
	"limits.devices":       {0, 100},
	"billing.trial_days":   {0, 90},
	"billing.grace_days":   {0, 30},
	"billing.renewal_days": {1, 30},
}

type SettingsService struct {
}

func NewSettingsService() *SettingsService {
	return &SettingsService{}
}

// All returns every whitelisted setting merged with defaults (I12), cached per
// request and, for settings.cache_ttl seconds, in the cache store.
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

	for key, value := range storedSettings() {
		if _, ok := settingSpecs[key]; !ok {
			continue // unknown rows never surface (I12)
		}
		values[key] = value
	}

	if ctx != nil {
		ctx.WithValue(settingsCacheKey, values)
	}

	return values
}

// storedSettings reads the settings rows (key → decoded value) through the cache.
func storedSettings() map[string]string {
	load := func() (map[string]string, error) {
		var rows []models.Setting
		if err := facades.Orm().Query().Get(&rows); err != nil {
			return nil, err
		}

		stored := make(map[string]string, len(rows))
		for _, row := range rows {
			stored[row.Key] = decodeSettingValue(row.Value)
		}

		return stored, nil
	}

	ttl := facades.Config().GetInt("settings.cache_ttl", 30)
	if ttl <= 0 {
		stored, _ := load()
		return stored
	}

	// Through rememberJSON: a JSON string survives any cache store (redis,
	// file), where a raw map would come back as something else and every
	// setting would silently fall back to its default.
	var stored map[string]string
	if err := rememberJSON(settingsStoreKey, time.Duration(ttl)*time.Second, func() (any, error) {
		return load()
	}, &stored); err != nil {
		facades.Log().Error("load settings: " + err.Error())
		return nil
	}

	return stored
}

// ForgetSettingsCache drops the cached settings rows; call it after writing
// the settings table outside Update.
func ForgetSettingsCache() {
	facades.Cache().Forget(settingsStoreKey)
}

// String returns one setting value (or its default) as a string.
func (r *SettingsService) String(ctx http.Context, key string) string {
	return r.All(ctx)[key]
}

// Int returns one setting value as an integer (its default when unparsable).
func (r *SettingsService) Int(ctx http.Context, key string) int {
	if n, err := strconv.Atoi(r.String(ctx, key)); err == nil {
		return n
	}
	n, _ := strconv.Atoi(settingSpecs[key].Default)

	return n
}

// TeamInviteLimit is the admin's default cap on invited seats per team
// (setting limits.team_invites, default 5). Code that enforces the cap asks
// TeamLimit(team, LimitTeamInvites), which an entitlement provider may
// override per team (D24).
func TeamInviteLimit() int {
	return NewSettingsService().Int(nil, "limits.team_invites")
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

	defer ForgetSettingsCache()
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
	if settingSpecs[key].Kind == "int" {
		n, err := strconv.Atoi(value)
		bounds := settingRanges[key]
		if err != nil || n < bounds[0] || n > bounds[1] {
			return "admin.settings.errors." + strings.ReplaceAll(key, ".", "_") + "_invalid"
		}

		return ""
	}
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
