package services

import (
	"sync"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/models"
)

// Entitlements (D24): what a team may use and how much. The core asks only
// here and never knows why the answer is what it is, so any business model
// can plug in — subscription plans, a payment gateway's merchant tiers,
// per-contract limits — without the core knowing about plans.
//
// Without a provider the answers are the admin's: limits.<key> settings for
// limits, the feature switches for capabilities (exactly the behaviour
// before entitlements existed). A module registers an EntitlementProvider
// to answer per team; providers are asked in registration order and the
// first with an opinion wins. A global feature switch always beats a
// provider: a feature the admin switched off is off for every team.

// Limit keys (per team). The default is the setting "limits.<key>".
const (
	LimitTeamInvites = "team_invites"             // invited seats besides the owner
	LimitAPITokens   = "api_tokens"               // working API tokens at once
	LimitAPITeamRate = "api_team_rate_per_minute" // API requests a minute across a team's tokens
	LimitNotes       = "notes"                    // notes of the Notes app
	LimitOpenTasks   = "open_tasks"               // tasks not done yet in the Tasks app
	LimitReminders   = "reminders"                // reminders still to be sent in the Reminders app
)

// TeamCapabilities are what a provider may grant or withhold per team:
// feature keys (the global switch still applies) and applications
// (app_<key>; the admin's offer still applies).
var TeamCapabilities = []string{FeatureInvitations, FeatureAPI, "app_" + AppNotes, "app_" + AppTasks, "app_" + AppReminders}

// EntitlementProvider answers for some teams. ok=false means "no opinion":
// the next provider, then the admin default, decides.
type EntitlementProvider interface {
	TeamLimit(team *models.Team, key string) (value int, ok bool)
	// ctx may be nil outside a request; what is read once can be kept on it.
	TeamAllows(ctx http.Context, team *models.Team, key string) (allowed bool, ok bool)
}

var (
	entitlementsMu       sync.RWMutex
	entitlementProviders []EntitlementProvider
)

// RegisterEntitlementProvider adds a provider (at boot, from a service
// provider of the module that owns the business rule).
func RegisterEntitlementProvider(provider EntitlementProvider) {
	entitlementsMu.Lock()
	defer entitlementsMu.Unlock()
	entitlementProviders = append(entitlementProviders, provider)
}

// builtinEntitlementProviders ship with the app (modules that answer only
// while their feature is on, e.g. billing); ResetEntitlementProviders
// restores them.
var builtinEntitlementProviders []EntitlementProvider

// ResetEntitlementProviders restores the built-in providers (tests).
func ResetEntitlementProviders() {
	SetEntitlementProviders(builtinEntitlementProviders...)
}

// SetEntitlementProviders replaces every provider (tests).
func SetEntitlementProviders(providers ...EntitlementProvider) {
	entitlementsMu.Lock()
	defer entitlementsMu.Unlock()
	entitlementProviders = providers
}

func providers() []EntitlementProvider {
	entitlementsMu.RLock()
	defer entitlementsMu.RUnlock()

	return entitlementProviders
}

// TeamLimit is team's value for a limit key.
func TeamLimit(team *models.Team, key string) int {
	if team != nil {
		for _, provider := range providers() {
			if value, ok := provider.TeamLimit(team, key); ok {
				return value
			}
		}
	}

	return NewSettingsService().Int(nil, "limits."+key)
}

// TeamAllows reports whether team may use a capability (a feature key).
// ctx may be nil outside a request.
func TeamAllows(ctx http.Context, team *models.Team, key string) bool {
	if IsFeature(key) && !FeatureEnabled(ctx, key) {
		return false
	}
	if team != nil {
		for _, provider := range providers() {
			if allowed, ok := provider.TeamAllows(ctx, team, key); ok {
				return allowed
			}
		}
	}

	return true
}

// TeamAllowances is TeamAllows for every capability (page context).
func TeamAllowances(ctx http.Context, team *models.Team) map[string]bool {
	out := make(map[string]bool, len(TeamCapabilities))
	for _, key := range TeamCapabilities {
		out[key] = TeamAllows(ctx, team, key)
	}

	return out
}
