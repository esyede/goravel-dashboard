package services

import (
	"context"

	"github.com/goravel/framework/auth/access"
	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

// Team abilities, registered on Goravel's Gate by AuthServiceProvider (§5 matrix).
// Arguments: "team" (*models.Team), "user" (*models.User) and, for the
// role-scoped ones, "role" (string).
const (
	AbilityManageProjects = "team.manage-projects"
	AbilityManageMembers  = "team.manage-members"
	AbilityManageSettings = "team.manage-settings"
	// AbilityAssignRole: may the user give "role" to someone (no self-escalation).
	AbilityAssignRole = "team.assign-role"
	// AbilityManageMember: may the user remove a member/invitation holding "role".
	AbilityManageMember = "team.manage-member"
)

// DefineTeamGates registers the team abilities on the gate. The role matrix
// in team_permission.go stays the single source of truth.
func DefineTeamGates(gate contractsaccess.Gate) {
	flag := func(name string) func(context.Context, map[string]any) contractsaccess.Response {
		return func(_ context.Context, args map[string]any) contractsaccess.Response {
			team, user, _ := gateArgs(args)
			return gateResponse(PermissionsFor(team, user).Can(name))
		}
	}

	gate.Define(AbilityManageProjects, flag("manage_projects"))
	gate.Define(AbilityManageMembers, flag("manage_members"))
	gate.Define(AbilityManageSettings, flag("manage_settings"))
	gate.Define(AbilityAssignRole, func(_ context.Context, args map[string]any) contractsaccess.Response {
		team, user, role := gateArgs(args)
		return gateResponse(CanAssignRole(team, user, role))
	})
	gate.Define(AbilityManageMember, func(_ context.Context, args map[string]any) contractsaccess.Response {
		team, user, role := gateArgs(args)
		return gateResponse(CanManageMember(team, user, role))
	})
}

// Allows checks a team ability for the user.
func Allows(ability string, team *models.Team, user *models.User) bool {
	return facades.Gate().Allows(ability, map[string]any{"team": team, "user": user})
}

// AllowsRole checks a role-scoped team ability (assign / manage a role).
func AllowsRole(ability string, team *models.Team, user *models.User, role string) bool {
	return facades.Gate().Allows(ability, map[string]any{"team": team, "user": user, "role": role})
}

func gateArgs(args map[string]any) (*models.Team, *models.User, string) {
	team, _ := args["team"].(*models.Team)
	user, _ := args["user"].(*models.User)
	role, _ := args["role"].(string)

	return team, user, role
}

func gateResponse(allowed bool) contractsaccess.Response {
	if allowed {
		return access.NewAllowResponse()
	}

	return access.NewDenyResponse(ErrTeamForbidden.Error())
}
