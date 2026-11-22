package support

import (
	"fmt"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

// SharedProps builds the Inertia shared props exactly as PRD §4.4.
// appName/defaultLocale come from SettingsService (support cannot read settings
// directly — I12 — and importing services here would cycle).
func SharedProps(ctx http.Context, appName, defaultLocale string, twoFactor bool) map[string]any {
	locale := ResolveLocale(ctx, defaultLocale)
	facades.Lang(ctx).SetLocale(locale)

	flash := map[string]any{"success": nil, "error": nil, "inviteLink": nil, "recoveryCodes": nil, "twoFactorSetup": nil, "apiToken": nil}
	errors := map[string]string{}

	if session := ctx.Request().Session(); session != nil {
		if value := session.Pull("flash.success"); value != nil {
			flash["success"] = value
		}
		if value := session.Pull("flash.error"); value != nil {
			flash["error"] = value
		}
		if value := session.Pull("flash.invite_link"); value != nil {
			flash["inviteLink"] = value
		}
		if value := session.Pull("flash.recovery_codes"); value != nil {
			flash["recoveryCodes"] = value
		}
		if value := session.Pull("flash.two_factor_setup"); value != nil {
			flash["twoFactorSetup"] = value
		}
		if value := session.Pull("flash.api_token"); value != nil {
			flash["apiToken"] = value
		}
		if values, ok := session.Pull("errors").(map[string]any); ok {
			for field, message := range values {
				errors[field] = fmt.Sprint(message)
			}
		}
	}

	return map[string]any{
		"auth": map[string]any{
			"user":  userProps(ctx),
			"admin": adminProps(ctx),
			"teams": teamsProps(ctx),
		},
		"currentTeam":   currentTeamProps(ctx),
		"impersonation": impersonationProps(ctx),
		"notifications": notificationsProps(ctx),
		"features":      map[string]any{"twoFactor": twoFactor},
		"locale":        locale,
		"appName":       appName,
		"flash":         flash,
		"errors":        errors,
	}
}

// notificationsProps builds the §4.4 block: unread count + the bell's latest
// previews (M11-2).
func notificationsProps(ctx http.Context) map[string]any {
	user := User(ctx)
	if user == nil {
		user = SessionUser(ctx)
	}

	latest := []any{}
	for _, row := range LatestNotifications(user, 5) {
		latest = append(latest, NotificationRow(row))
	}

	return map[string]any{
		"unread": UnreadCount(user),
		"latest": latest,
	}
}

// teamsProps lists the user's teams (§4.4). Like userProps it falls back to
// the session user, so error pages outside the auth middleware still know the
// visitor's team.
func teamsProps(ctx http.Context) []any {
	user := User(ctx)
	if user == nil {
		user = SessionUser(ctx)
	}
	if user == nil {
		return []any{}
	}

	var memberships []models.TeamUser
	if err := facades.Orm().Query().Where("user_id", user.ID).OrderBy("id").Get(&memberships); err != nil {
		return []any{}
	}

	teams := make([]any, 0, len(memberships))
	for _, membership := range memberships {
		var team models.Team
		if err := facades.Orm().Query().Where("id", membership.TeamID).FirstOrFail(&team); err != nil {
			continue
		}

		teams = append(teams, map[string]any{
			"id":      team.ID,
			"name":    team.Name,
			"isOwner": team.OwnerID == user.ID,
		})
	}

	return teams
}

// currentTeamProps builds the §4.4 currentTeam block; null outside /teams/{team}/….
func currentTeamProps(ctx http.Context) map[string]any {
	team := Team(ctx)
	if team == nil {
		return nil
	}

	permissions := map[string]any{
		"manage_projects": false,
		"manage_members":  false,
		"manage_settings": false,
	}
	if value, ok := ctx.Value("teamPermissions").(map[string]any); ok {
		permissions = value
	}

	user := User(ctx)
	role, _ := ctx.Value("teamRole").(string)

	return map[string]any{
		"id":          team.ID,
		"name":        team.Name,
		"isOwner":     user != nil && team.OwnerID == user.ID,
		"role":        role,
		"permissions": permissions,
	}
}

func userProps(ctx http.Context) map[string]any {
	user := User(ctx)
	if user == nil {
		// Routes without the Authenticate middleware still reflect the session (§4.3).
		user = SessionUser(ctx)
	}
	if user == nil {
		return nil
	}

	return map[string]any{
		"id":     user.ID,
		"name":   user.Name,
		"email":  user.Email,
		"locale": user.Locale,
	}
}

// impersonationProps builds the §4.4 impersonation block (M7-3): non-null while active.
func impersonationProps(ctx http.Context) map[string]any {
	session := ctx.Request().Session()
	if session == nil {
		return nil
	}

	impersonatorID := session.Get("impersonator_admin_id")
	if impersonatorID == nil {
		return nil
	}

	var admin models.Admin
	if err := facades.Orm().Query().Where("id", impersonatorID).FirstOrFail(&admin); err != nil {
		return nil
	}

	return map[string]any{"adminName": admin.Name}
}

// adminProps builds the §4.4 auth.admin block (M6-2).
func adminProps(ctx http.Context) map[string]any {
	admin := Admin(ctx)
	if admin == nil {
		admin = SessionAdmin(ctx)
	}
	if admin == nil {
		return nil
	}

	return map[string]any{
		"id":     admin.ID,
		"name":   admin.Name,
		"email":  admin.Email,
		"locale": admin.Locale,
	}
}
