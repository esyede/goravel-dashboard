package services

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/database/orm"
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

// settingsVersionKey is bumped on every write; the rows are cached under
// the version read before them. A reader that read the rows just before a
// write stores them under the old version, which no later reader asks for,
// so a stale copy never outlives the write.
const settingsVersionKey = "settings.version"

func settingsRowsKey() string {
	return fmt.Sprintf("%s.%d", settingsStoreKey, facades.Cache().GetInt64(settingsVersionKey, 0))
}

// SettingField describes one whitelisted setting key (I12). Feature specs
// (features.go) and the system cards (setting_fields.go) declare their
// fields with it; the admin forms are rendered from the same list.
type SettingField struct {
	Key     string
	Kind    string // string | bool | int | select | secret
	Group   string
	Default string
	// Min and Max bound an int (inclusive).
	Min, Max int
	// Options are the values a select accepts.
	Options []string
	// Env names an environment variable used as the fallback while the
	// admin panel has no value for the field (older .env deployments keep
	// working; saving the field in the panel moves it to the database).
	Env string
	// Email: a string that must be an address when set.
	Email bool
	// Hidden fields are saved by code (an OAuth token), never rendered.
	Hidden bool
	// Label and Help are fallbacks when the field has no lang keys (a
	// third-party gateway adapter, for example).
	Label, Help string
}

// Kinds of setting fields.
const (
	KindString = "string"
	KindBool   = "bool"
	KindInt    = "int"
	KindSelect = "select"
	KindSecret = "secret"
	// KindLines is several lines of text, one entry per line.
	KindLines = "lines"
)

// settingSpecs is the strict I12 whitelist; unknown keys are rejected.
// Feature and system fields register themselves (registerSettingFields).
var settingSpecs = map[string]SettingField{
	"site.faq_visible":   {Kind: KindBool, Group: "site", Default: "true"},
	"site.faq.en":        {Kind: KindString, Group: "site"},
	"site.faq.id":        {Kind: KindString, Group: "site"},
	"site.terms.en":      {Kind: KindString, Group: "site"},
	"site.terms.id":      {Kind: KindString, Group: "site"},
	"app.name":           {Kind: KindString, Group: "app"},
	"app.support_email":  {Kind: KindString, Group: "app"},
	"app.default_locale": {Kind: KindString, Group: "app", Default: "en"},
	// Every page and email in the default locale; the language switchers
	// are hidden and members' own choice is ignored (LockedLocale).
	"app.lock_locale": {Kind: KindBool, Group: "app", Default: "false"},
	// Dates are stored in UTC (app.timezone); this is the zone people read.
	"app.display_timezone": {Kind: KindSelect, Group: "app", Default: "UTC", Options: support.Timezones},
	// Every member reads times in the display timezone; their own zone is
	// ignored and kept (support.MemberZone).
	"app.lock_timezone":           {Kind: KindBool, Group: "app", Default: "false"},
	"auth.signup_enabled":         {Kind: KindBool, Group: "access", Default: "true"},
	"app.maintenance":             {Kind: KindBool, Group: "maintenance", Default: "false"},
	"security.two_factor_enabled": {Kind: KindBool, Group: "security", Default: "true"},
	"security.require_admin_2fa":  {Kind: KindBool, Group: "security", Default: "false"},
	"security.passkey_enabled":    {Kind: KindBool, Group: "security", Default: "false"},
}

// registerSettingFields adds fields to the whitelist (group = where they
// live: a feature key or a system card).
func registerSettingFields(group string, fields []SettingField) {
	for _, field := range fields {
		field.Group = group
		settingSpecs[field.Key] = field
	}
}

// SettingSpec returns a whitelisted field (ok false for unknown keys).
func SettingSpec(key string) (SettingField, bool) {
	field, ok := settingSpecs[key]
	if ok {
		field.Key = key
	}

	return field, ok
}

type SettingsService struct {
}

func NewSettingsService() *SettingsService {
	return &SettingsService{}
}

// All returns every whitelisted setting merged with defaults (I12), cached per
// request and, for settings.cache_ttl seconds, in the cache store. The map is
// shared between requests: callers must not modify it.
func (r *SettingsService) All(ctx http.Context) map[string]string {
	return currentSettings(ctx).all
}

// settingsSnapshot is one decoded copy of the settings rows. It is shared
// between requests and goroutines, so it is never modified once built.
type settingsSnapshot struct {
	raw    string            // the cached JSON it was decoded from
	stored map[string]string // the rows (key → decoded value)
	all    map[string]string // every whitelisted key, defaults filled in
}

// lastSettings is the last snapshot built: while the cache store returns the
// same JSON, no request decodes it again.
var lastSettings atomic.Pointer[settingsSnapshot]

// currentSettings is the request's snapshot (built once per request; ctx may
// be nil outside one).
func currentSettings(ctx http.Context) *settingsSnapshot {
	if ctx != nil {
		if cached, ok := ctx.Value(settingsCacheKey).(*settingsSnapshot); ok {
			return cached
		}
	}

	snapshot := loadSettings()
	if ctx != nil {
		ctx.WithValue(settingsCacheKey, snapshot)
	}

	return snapshot
}

// loadSettings reads the settings rows through the cache store.
func loadSettings() *settingsSnapshot {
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
		stored, err := load()
		if err != nil {
			return settingsFallback(err)
		}
		snapshot := newSettingsSnapshot("", stored)
		lastSettings.Store(snapshot)

		return snapshot
	}

	// Cached as JSON text: a string survives any cache store (redis, file),
	// where a raw map would come back as something else and every setting
	// would silently fall back to its default.
	raw, err := rememberRaw(settingsRowsKey(), time.Duration(ttl)*time.Second, func() (any, error) {
		return load()
	})
	if err != nil {
		return settingsFallback(err)
	}
	if last := lastSettings.Load(); last != nil && last.raw == raw {
		return last
	}

	var stored map[string]string
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		facades.Log().Error("decode settings: " + err.Error())
	}
	snapshot := newSettingsSnapshot(raw, stored)
	lastSettings.Store(snapshot)

	return snapshot
}

// settingsFallback answers a failed read with the last settings this process
// saw: the defaults would switch maintenance and required admin 2FA off.
func settingsFallback(err error) *settingsSnapshot {
	facades.Log().Error("load settings: " + err.Error())
	if last := lastSettings.Load(); last != nil {
		return last
	}

	return newSettingsSnapshot("", nil)
}

func newSettingsSnapshot(raw string, stored map[string]string) *settingsSnapshot {
	all := make(map[string]string, len(settingSpecs))
	for key := range settingSpecs {
		all[key] = defaultSetting(key)
	}
	for key, value := range stored {
		if _, ok := settingSpecs[key]; ok { // unknown rows never surface (I12)
			all[key] = value
		}
	}

	return &settingsSnapshot{raw: raw, stored: stored, all: all}
}

// ForgetSettingsCache drops the cached settings rows; call it after writing
// the settings table outside Update.
func ForgetSettingsCache() {
	if _, err := facades.Cache().Increment(settingsVersionKey); err != nil {
		facades.Log().Error("settings cache: " + err.Error())
	}
	support.ForgetDisplayZone()
}

// String returns one setting's effective value: the value saved in the
// admin panel (secrets decrypted), else the field's environment variable,
// else the default.
func (r *SettingsService) String(ctx http.Context, key string) string {
	settings := currentSettings(ctx)
	field, known := settingSpecs[key]
	if known && field.Env != "" && settings.stored[key] == "" {
		if value, set := EnvOverride(field.Env); set {
			return value
		}
	}
	value := settings.all[key]
	if known && field.Kind == KindSecret && value != "" {
		plain, err := facades.Crypt().DecryptString(value)
		if err != nil {
			// APP_KEY changed since it was stored: it must be entered again.
			facades.Log().Error("setting " + key + " cannot be decrypted (APP_KEY changed?); enter it again")
			return ""
		}
		return plain
	}

	return value
}

// Stored reports whether the admin panel holds a (non-empty) value for key.
func (r *SettingsService) Stored(key string) bool {
	return loadSettings().stored[key] != ""
}

// FromEnv reports the environment variable a field's value currently comes
// from ("" when it is stored in the database or has none).
func (r *SettingsService) FromEnv(key string) string {
	field, known := settingSpecs[key]
	if !known || field.Env == "" || r.Stored(key) {
		return ""
	}
	if _, set := EnvOverride(field.Env); set {
		return field.Env
	}

	return ""
}

// EnvOverride reports the value of an environment variable (or .env entry)
// a setting falls back to; empty counts as not set.
func EnvOverride(name string) (string, bool) {
	raw := facades.Config().Env(name)
	if raw == nil {
		return "", false
	}
	value := strings.TrimSpace(fmt.Sprint(raw))

	return value, value != ""
}

// SecretHint is how a stored secret shows in the admin panel: never the
// value, only that one is set and its last four characters.
func (r *SettingsService) SecretHint(ctx http.Context, key string) string {
	value := r.String(ctx, key)
	if value == "" {
		return ""
	}
	if len(value) <= 4 {
		return "••••"
	}

	return "••••" + value[len(value)-4:]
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
	return defaultSetting(key)
}

func defaultSetting(key string) string {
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

// ClearSecret, as the value of a secret field, removes the stored secret
// (an empty value keeps it: secrets are write-only in the forms).
const ClearSecret = "\x00clear"

// Update validates and upserts whitelisted settings (I12). It returns one
// error lang key per rejected field; an empty map means every value was stored.
// Secrets are stored encrypted with APP_KEY; an empty secret keeps the
// stored one.
func (r *SettingsService) Update(values map[string]string) map[string]string {
	errors := map[string]string{}
	safe := map[string]string{}

	for key, value := range values {
		field, ok := settingSpecs[key]
		if !ok {
			errors[key] = "admin.settings.errors.unknown_key"
			continue
		}
		if field.Kind == KindSecret {
			switch value {
			case "":
				continue
			case ClearSecret:
				safe[key] = ""
				continue
			}
		}
		if field.Kind != KindSecret {
			value = strings.TrimSpace(value)
		}
		if message := validateSetting(key, value); message != "" {
			errors[key] = message
			continue
		}
		if field.Kind == KindSecret {
			encrypted, err := facades.Crypt().EncryptString(value)
			if err != nil {
				errors[key] = "app.errors.server"
				continue
			}
			value = encrypted
		}
		safe[key] = value
	}

	if len(errors) > 0 {
		return errors
	}

	// One transaction: a form saves all of its fields or none of them.
	defer ForgetSettingsCache()
	failed := ""
	save := func(tx orm.Query) error {
		// In one order: two saves at once never wait on each other's rows.
		for _, key := range slices.Sorted(maps.Keys(safe)) {
			value := safe[key]
			encoded, err := json.Marshal(value)
			if err != nil {
				failed = key
				return err
			}

			var row models.Setting
			if err := tx.UpdateOrCreate(&row, models.Setting{Key: key},
				models.Setting{Value: models.JSON(encoded), Group: settingSpecs[key].Group}); err != nil {
				failed = key
				return err
			}
		}

		return nil
	}
	err := facades.Orm().Transaction(save)
	// A save beside this one inserted a key first: once more, which now
	// updates that row.
	if support.UniqueViolation(err) {
		err = facades.Orm().Transaction(save)
	}
	if err != nil {
		facades.Log().Error(fmt.Sprintf("save setting %s: %v", failed, err))
		errors[failed] = "app.errors.server"
	}

	return errors
}

// validateSetting enforces the I12 types; returns an error lang key or "".
func validateSetting(key, value string) string {
	field := settingSpecs[key]
	switch field.Kind {
	case KindInt:
		n, err := strconv.Atoi(value)
		if err != nil || n < field.Min || n > field.Max {
			return SettingErrorRange
		}
		return ""
	case KindBool:
		if value != "true" && value != "false" {
			return "admin.settings.errors.invalid"
		}
		return ""
	case KindSelect:
		if !slices.Contains(field.Options, value) {
			return "admin.settings.errors.invalid"
		}
		return ""
	case KindSecret:
		if len(value) > 2000 {
			return "admin.settings.errors.too_long"
		}
		return ""
	case KindLines:
		if utf8.RuneCountInString(value) > 4000 {
			return "admin.settings.errors.too_long"
		}
		return ""
	}
	if field.Group == "site" && field.Kind == KindString {
		if len(value) > SiteContentLimit {
			return "admin.settings.errors.too_long"
		}
		return ""
	}
	if len(value) > 255 {
		return "admin.settings.errors.too_long"
	}
	if field.Email && value != "" {
		if _, err := mail.ParseAddress(value); err != nil {
			return "admin.settings.errors.email_invalid"
		}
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

// SettingErrorRange is the error of an int outside its bounds; forms show
// it with the field's :min and :max.
const SettingErrorRange = "admin.settings.errors.int_range"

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

func AdminMFARequired(ctx http.Context) bool {
	return facades.Config().GetBool("app.admin_require_mfa") ||
		(TwoFactorEnabled(ctx) && NewSettingsService().Bool(ctx, "security.require_admin_2fa"))
}

// LockedLocale returns the default locale while the app is locked to it
// (app.lock_locale): pages, emails and every member then use it, whatever
// they chose.
func LockedLocale(ctx http.Context) (string, bool) {
	settings := NewSettingsService()
	if !settings.Bool(ctx, "app.lock_locale") {
		return "", false
	}
	locale := settings.String(ctx, "app.default_locale")
	if !support.IsAllowedLocale(locale) {
		return "", false
	}

	return locale, true
}

// VisitorLocale is the language a request is shown in: the locked locale,
// else the account's, the session's or the app default (support.ResolveLocale).
func VisitorLocale(ctx http.Context) string {
	if locked, ok := LockedLocale(ctx); ok {
		return locked
	}

	return support.ResolveLocale(ctx, NewSettingsService().String(ctx, "app.default_locale"))
}
