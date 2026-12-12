package services

import (
	"github.com/goravel/framework/contracts/http"
)

// Feature keys: optional modules an admin can switch off globally. Turning a
// feature off hides its UI and closes its routes (web 404, API 404); its data
// stays in the database and comes back when the feature is switched on.
// Core flows (auth, teams, the admin panel, settings) are never optional.
const (
	FeatureInvitations     = "invitations"
	FeatureAPI             = "api"
	FeatureNotifications   = "notifications"
	FeatureEmailChange     = "email_change"
	FeatureDataExport      = "data_export"
	FeatureAccountDeletion = "account_deletion"
	FeatureImpersonation   = "impersonation"
	FeatureLogViewer       = "log_viewer"
	FeatureKYC             = "kyc"
	FeatureDevices         = "devices"
	FeatureBanners         = "banners"
	FeatureNews            = "news"
	FeatureBilling         = "billing"
	FeatureTurnstile       = "turnstile"
	FeatureBackup          = "backup"
	FeatureAlerts          = "alerts"
	FeatureMCP             = "mcp"
)

// FeatureSpec describes one switchable feature.
type FeatureSpec struct {
	Key   string
	Group string // team | content | integrations | account | security | admin
	// Compliance marks features that may be legally required (GDPR); the
	// admin UI warns before they are switched off.
	Compliance bool
	// Off: the feature starts switched off (it needs setup first).
	Off bool
	// Settings are the feature's own fields, edited in its modal on
	// Settings › Features (stored like every setting; see SettingField).
	Settings []SettingField
}

// Features is the registry, in display order (the admin page groups
// consecutive entries: keep a group's features together).
var Features = []FeatureSpec{
	{Key: FeatureInvitations, Group: "team", Settings: []SettingField{
		// Invited seats per team: members besides the owner plus open
		// invitations (a plan's entitlement may override it, D24).
		{Key: "limits.team_invites", Kind: KindInt, Default: "5", Min: 1, Max: 1000},
		{Key: "invitations.expiry_days", Kind: KindInt, Default: "7", Min: 1, Max: 90},
		// Invitations sent or resent by one team in 24 hours, against spam.
		{Key: "limits.team_invites_per_day", Kind: KindInt, Default: "20", Min: 1, Max: 1000},
	}},
	{Key: FeatureBilling, Group: "team", Off: true, Settings: []SettingField{
		// D25: free trial length (0 = no trial), days a lapsed paid plan
		// keeps working, days before the end the renewal invoice is issued.
		{Key: "billing.trial_days", Kind: KindInt, Default: "14", Min: 0, Max: 90},
		{Key: "billing.grace_days", Kind: KindInt, Default: "3", Min: 0, Max: 30},
		{Key: "billing.renewal_days", Kind: KindInt, Default: "7", Min: 1, Max: 30},
		// Each payment gateway brings its own fields (GatewaySettings),
		// listed in the Billing modal.
	}},
	{Key: FeatureBanners, Group: "content", Settings: []SettingField{
		{Key: "banners.dashboard_count", Kind: KindInt, Default: "3", Min: 1, Max: 10},
		{Key: "banners.image_max_mb", Kind: KindInt, Default: "2", Min: 1, Max: 10},
	}},
	{Key: FeatureNews, Group: "content", Settings: []SettingField{
		{Key: "news.dashboard_count", Kind: KindInt, Default: "4", Min: 1, Max: 8},
		// Images added in the article editor.
		{Key: "news.image_max_mb", Kind: KindInt, Default: "2", Min: 1, Max: 10},
	}},
	{Key: FeatureAPI, Group: "integrations", Settings: []SettingField{
		// Working tokens per team at once (a plan's entitlement may override it, D24).
		{Key: "limits.api_tokens", Kind: KindInt, Default: "5", Min: 1, Max: 1000},
		// Requests a minute shared by all of a team's tokens, on top of
		// api.rate_per_minute per token (a plan may override it, D24).
		{Key: "limits.api_team_rate_per_minute", Kind: KindInt, Default: "300", Min: 1, Max: 100000},
		// Longest lifetime of a new token in days (0 = no limit): a leaked
		// token should not work forever.
		{Key: "api.max_token_days", Kind: KindInt, Default: "90", Min: 0, Max: 3650},
		{Key: "api.rate_per_minute", Kind: KindInt, Default: "60", Min: 1, Max: 10000},
	}},
	{Key: FeatureNotifications, Group: "account", Settings: []SettingField{
		// Read notifications older than this are pruned (0 = keep forever).
		{Key: "prune.notifications_days", Kind: KindInt, Default: "90", Min: 0, Max: 3650, Env: "PRUNE_NOTIFICATIONS_DAYS"},
	}},
	{Key: FeatureEmailChange, Group: "account"},
	{Key: FeatureDataExport, Group: "account", Compliance: true},
	{Key: FeatureAccountDeletion, Group: "account", Compliance: true},
	{Key: FeatureKYC, Group: "account", Settings: []SettingField{
		// Per photo; two photos must fit the 12 MB request body limit.
		{Key: "kyc.max_upload_mb", Kind: KindInt, Default: "5", Min: 1, Max: 5},
		// The reject dialog's choices; empty = the standard list in the
		// admin's language (admin.kyc.default_reasons).
		{Key: "kyc.rejection_reasons", Kind: KindLines},
	}},
	{Key: FeatureDevices, Group: "account", Settings: []SettingField{
		// Signed-in devices per account; 0 = unlimited (the least recently
		// used device is signed out when a new one goes over).
		{Key: "limits.devices", Kind: KindInt, Default: "10", Min: 0, Max: 100},
	}},
	// Cloudflare Turnstile on the member login form; needs both keys first
	// (on without them, the login works without a challenge).
	{Key: FeatureTurnstile, Group: "security", Off: true, Settings: []SettingField{
		{Key: "turnstile.site_key", Kind: KindString, Env: "TURNSTILE_SITE_KEY"},
		{Key: "turnstile.secret_key", Kind: KindSecret, Env: "TURNSTILE_SECRET_KEY"},
	}},
	{Key: FeatureImpersonation, Group: "admin"},
	{Key: FeatureLogViewer, Group: "admin"},
	// Mails every admin when jobs fail for good, the queue stops moving or
	// payment messages are refused (admin_alerts.go, admin:alerts).
	{Key: FeatureAlerts, Group: "admin", Settings: []SettingField{
		{Key: "alerts.cooldown_minutes", Kind: KindInt, Default: "60", Min: 5, Max: 10080},
		{Key: "alerts.queue_stuck_minutes", Kind: KindInt, Default: "15", Min: 1, Max: 1440},
	}},
	// Read-only panel data for an admin's AI client over the Model Context
	// Protocol (mcp.go, /api/mcp); each admin mints their own tokens.
	{Key: FeatureMCP, Group: "admin", Off: true, Settings: []SettingField{
		{Key: "mcp.token_days", Kind: KindInt, Default: "90", Min: 1, Max: 365},
		{Key: "mcp.rate_per_minute", Kind: KindInt, Default: "60", Min: 1, Max: 1000},
	}},
	// Database + uploads archives (backup.go) on BACKUP_SCHEDULE; the disk
	// should not be the only copy of the data (s3 or gdrive rather than
	// local). "s3" is its own bucket (storage_backup_s3.go; the uploads'
	// AWS_* the fallback). "gdrive" connects the admin's Google account (gdrive_oauth.go,
	// the Google Drive block of the modal); its token and folder are stored
	// here, never in .env, so they move with the database. The OAuth client
	// is the developer's own (one per app, GDRIVE_CLIENT_*), or one an
	// installation saves in the panel.
	{Key: FeatureBackup, Group: "admin", Off: true, Settings: []SettingField{
		{Key: "backup.disk", Kind: KindSelect, Default: "local", Options: []string{"local", "s3", "gdrive"}, Env: "BACKUP_DISK"},
		{Key: "backup.keep", Kind: KindInt, Default: "7", Min: 1, Max: 365},
		{Key: "backup.s3_key", Kind: KindString, Env: "AWS_ACCESS_KEY_ID"},
		{Key: "backup.s3_secret", Kind: KindSecret, Env: "AWS_ACCESS_KEY_SECRET"},
		{Key: "backup.s3_region", Kind: KindString, Env: "AWS_REGION"},
		{Key: "backup.s3_bucket", Kind: KindString, Env: "AWS_BUCKET"},
		{Key: "backup.s3_endpoint", Kind: KindString, Env: "AWS_ENDPOINT"},
		{Key: "backup.s3_path_style", Kind: KindBool, Default: "true", Env: "AWS_USE_PATH_STYLE"},
		{Key: "gdrive.oauth_client_id", Kind: KindString, Env: "GDRIVE_CLIENT_ID"},
		{Key: "gdrive.oauth_client_secret", Kind: KindSecret, Env: "GDRIVE_CLIENT_SECRET"},
		{Key: "gdrive.refresh_token", Kind: KindSecret, Hidden: true},
		{Key: "gdrive.folder_id", Kind: KindString, Hidden: true},
	}},
}

// FeatureSpecOf returns a registered feature.
func FeatureSpecOf(key string) (FeatureSpec, bool) {
	for _, feature := range Features {
		if feature.Key == key {
			return feature, true
		}
	}

	return FeatureSpec{}, false
}

// FeatureSettingKey is the settings row that stores a feature's switch.
func FeatureSettingKey(key string) string {
	return "features." + key
}

func init() {
	for _, feature := range Features {
		value := "true"
		if feature.Off {
			value = "false"
		}
		settingSpecs[FeatureSettingKey(feature.Key)] = SettingField{Kind: KindBool, Group: "features", Default: value}
		registerSettingFields(feature.Key, feature.Settings)
	}
	registerSettingFields("teams", TeamSettings)
	registerSettingFields("mail", MailSettings)
	registerSettingFields("retention", RetentionSettings)
	registerSettingFields("login_guard", LoginGuardSettings)
}

// IsFeature reports whether key is a registered feature.
func IsFeature(key string) bool {
	for _, feature := range Features {
		if feature.Key == key {
			return true
		}
	}

	return false
}

// FeatureEnabled reports whether a feature is on (default: on). Settings are
// cached per request, so calling it repeatedly is cheap.
func FeatureEnabled(ctx http.Context, key string) bool {
	return NewSettingsService().Bool(ctx, FeatureSettingKey(key))
}

// FeatureStates returns every feature's state, for templates and shared props.
func FeatureStates(ctx http.Context) map[string]bool {
	states := make(map[string]bool, len(Features))
	for _, feature := range Features {
		states[feature.Key] = FeatureEnabled(ctx, feature.Key)
	}

	return states
}
