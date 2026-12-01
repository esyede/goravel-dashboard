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
)

// FeatureSpec describes one switchable feature.
type FeatureSpec struct {
	Key   string
	Group string // team | content | integrations | account | admin
	// Compliance marks features that may be legally required (GDPR); the
	// admin UI warns before they are switched off.
	Compliance bool
	// Off: the feature starts switched off (it needs setup first).
	Off bool
}

// Features is the registry, in display order (the admin page groups
// consecutive entries: keep a group's features together).
var Features = []FeatureSpec{
	{Key: FeatureInvitations, Group: "team"},
	{Key: FeatureBilling, Group: "team", Off: true},
	{Key: FeatureBanners, Group: "content"},
	{Key: FeatureNews, Group: "content"},
	{Key: FeatureAPI, Group: "integrations"},
	{Key: FeatureNotifications, Group: "account"},
	{Key: FeatureEmailChange, Group: "account"},
	{Key: FeatureDataExport, Group: "account", Compliance: true},
	{Key: FeatureAccountDeletion, Group: "account", Compliance: true},
	{Key: FeatureKYC, Group: "account"},
	{Key: FeatureDevices, Group: "account"},
	{Key: FeatureImpersonation, Group: "admin"},
	{Key: FeatureLogViewer, Group: "admin"},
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
		settingSpecs[FeatureSettingKey(feature.Key)] = settingSpec{Kind: "bool", Group: "features", Default: value}
	}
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
