package services

import (
	"strings"

	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

// Team roles (D11). The owner role is implicit for teams.owner_id and never assignable.
const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleEditor = "editor"
	RoleViewer = "viewer"
)

// DefaultRole is what a new invitee gets when nothing is picked (§5).
const DefaultRole = RoleEditor

// AssignableRoles lists the roles a member can hold, strongest first.
var AssignableRoles = []string{RoleAdmin, RoleEditor, RoleViewer}

// Permissions is the capability set derived from a role (§5 matrix).
type Permissions struct {
	ManageProjects bool `json:"manage_projects"`
	ManageMembers  bool `json:"manage_members"`
	ManageSettings bool `json:"manage_settings"`
}

// AllPermissions is the owner's (and admin's) set (I1).
func AllPermissions() Permissions {
	return Permissions{ManageProjects: true, ManageMembers: true, ManageSettings: true}
}

// RolePermissions maps a role to its capabilities; unknown roles get nothing.
func RolePermissions(role string) Permissions {
	switch role {
	case RoleOwner, RoleAdmin:
		return AllPermissions()
	case RoleEditor:
		return Permissions{ManageProjects: true}
	}

	return Permissions{}
}

// NormalizeRole lowercases a role and returns "" unless it is assignable.
func NormalizeRole(role string) string {
	role = strings.ToLower(strings.TrimSpace(role))
	for _, assignable := range AssignableRoles {
		if role == assignable {
			return role
		}
	}

	return ""
}

// CanAssignRole reports whether the actor may give that role to someone:
// the owner assigns any role, admins only editor/viewer (no self-escalation).
func CanAssignRole(team *models.Team, actor *models.User, role string) bool {
	if NormalizeRole(role) == "" {
		return false
	}
	if IsOwner(team, actor) {
		return true
	}

	return RoleFor(team, actor) == RoleAdmin && role != RoleAdmin
}

// CanManageMember reports whether the actor may remove the member or revoke
// their seat: owner → anyone but themselves, admin → editors and viewers only.
func CanManageMember(team *models.Team, actor *models.User, memberRole string) bool {
	if memberRole == RoleOwner {
		return false
	}
	if IsOwner(team, actor) {
		return true
	}

	return RoleFor(team, actor) == RoleAdmin && memberRole != RoleAdmin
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

// Map renders the flags for shared props (§4.4).
func (p Permissions) Map() map[string]any {
	return map[string]any{
		"manage_projects": p.ManageProjects,
		"manage_members":  p.ManageMembers,
		"manage_settings": p.ManageSettings,
	}
}

// IsOwner reports whether the user heads the team (§5, D11).
func IsOwner(team *models.Team, user *models.User) bool {
	return team != nil && user != nil && team.OwnerID == user.ID
}

// IsMember reports whether the user belongs to the team (owner included).
func IsMember(team *models.Team, user *models.User) bool {
	return RoleFor(team, user) != ""
}

// RoleFor returns the user's role in the team, "" when they are not a member.
func RoleFor(team *models.Team, user *models.User) string {
	if team == nil || user == nil {
		return ""
	}
	if IsOwner(team, user) {
		return RoleOwner
	}

	var member models.TeamUser
	if err := facades.Orm().Query().Where("team_id", team.ID).Where("user_id", user.ID).FirstOrFail(&member); err != nil {
		return ""
	}

	return member.Role
}

// PermissionsFor returns the actor's effective flags (all-true for the owner, I1).
func PermissionsFor(team *models.Team, user *models.User) Permissions {
	return RolePermissions(RoleFor(team, user))
}
