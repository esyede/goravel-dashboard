package services

import (
	"encoding/json"

	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

// Permissions is the per-member flag set stored in team_user.permissions (§5).
type Permissions struct {
	ManageProjects bool `json:"manage_projects"`
	ManageMembers  bool `json:"manage_members"`
	ManageSettings bool `json:"manage_settings"`
}

// DefaultPermissions is what a new member gets (§5).
func DefaultPermissions() Permissions {
	return Permissions{ManageProjects: true}
}

// AllPermissions is the owner's read-only set (§5, I1).
func AllPermissions() Permissions {
	return Permissions{ManageProjects: true, ManageMembers: true, ManageSettings: true}
}

// Can reports whether the flag is granted.
func (p Permissions) Can(flag string) bool {
	switch flag {
	case "manage_projects":
		return p.ManageProjects
	case "manage_members":
		return p.ManageMembers
	case "manage_settings":
		return p.ManageSettings
	}

	return false
}

// permissionsJSON encodes flags for the jsonb column (all keys always present, §5).
func PermissionsJSON(p Permissions) models.JSON {
	value, err := json.Marshal(p)
	if err != nil {
		return models.JSON(`{"manage_projects":false,"manage_members":false,"manage_settings":false}`)
	}

	return models.JSON(value)
}

// IsOwner reports whether the user heads the team (§5, D11).
func IsOwner(team *models.Team, user *models.User) bool {
	return team != nil && user != nil && team.OwnerID == user.ID
}

// IsMember reports whether the user belongs to the team (owner included).
func IsMember(team *models.Team, user *models.User) bool {
	if IsOwner(team, user) {
		return true
	}

	total, err := facades.Orm().Query().Model(&models.TeamUser{}).
		Where("team_id", team.ID).Where("user_id", user.ID).Count()

	return err == nil && total > 0
}

// Map renders the flags for shared props (§4.4).
func (p Permissions) Map() map[string]any {
	return map[string]any{
		"manage_projects": p.ManageProjects,
		"manage_members":  p.ManageMembers,
		"manage_settings": p.ManageSettings,
	}
}

// ParsePermissions decodes a team_user.permissions jsonb value.
func ParsePermissions(raw models.JSON) Permissions {
	p := Permissions{}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &p)
	}

	return p
}
