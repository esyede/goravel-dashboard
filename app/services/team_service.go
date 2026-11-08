package services

import (
	"errors"
	"fmt"

	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

var (
	ErrTeamForbidden      = errors.New("team.forbidden")
	ErrTeamOwnerProtected = errors.New("team.owner_protected")
	ErrTeamNotFound       = errors.New("team.not_found")
)

// TeamService owns every team rule (I1–I2) so controllers never re-implement them.
type TeamService struct {
}

func NewTeamService() *TeamService {
	return &TeamService{}
}

// EnsurePersonalTeam creates the idempotent "Personal" team at auto-registration (I7).
func (r *TeamService) EnsurePersonalTeam(user *models.User) error {
	var existing models.TeamUser
	if err := facades.Orm().Query().Where("user_id", user.ID).FirstOrFail(&existing); err == nil {
		return nil
	}

	name := user.Name
	if name == "" {
		name = "Personal"
	}

	if _, err := r.CreateTeam(user, name); err != nil {
		return fmt.Errorf("create personal team: %w", err)
	}

	return nil
}

// PermissionsFor returns the actor's effective flags: all-true for the owner (I1).
func PermissionsFor(team *models.Team, user *models.User) Permissions {
	if IsOwner(team, user) {
		return AllPermissions()
	}

	var member models.TeamUser
	if err := facades.Orm().Query().Where("team_id", team.ID).Where("user_id", user.ID).FirstOrFail(&member); err != nil {
		return Permissions{}
	}

	return ParsePermissions(member.Permissions)
}

// CreateTeam makes the actor the head user with an all-true membership row (D11).
func (r *TeamService) CreateTeam(user *models.User, name string) (*models.Team, error) {
	team := models.Team{
		Name:    name,
		OwnerID: user.ID,
	}

	if err := facades.Orm().Query().Create(&team); err != nil {
		return nil, fmt.Errorf("create team: %w", err)
	}

	member := models.TeamUser{
		TeamID:      team.ID,
		UserID:      user.ID,
		Permissions: PermissionsJSON(AllPermissions()),
	}

	if err := facades.Orm().Query().Create(&member); err != nil {
		return nil, fmt.Errorf("create team membership: %w", err)
	}

	user.CurrentTeamID = team.ID
	if err := facades.Orm().Query().Save(user); err != nil {
		return nil, fmt.Errorf("set current team: %w", err)
	}

	return &team, nil
}

// RenameTeam needs owner or manage_settings (§5 matrix).
func (r *TeamService) RenameTeam(user *models.User, team *models.Team, name string) error {
	if !PermissionsFor(team, user).Can("manage_settings") {
		return ErrTeamForbidden
	}

	team.Name = name
	if err := facades.Orm().Query().Save(team); err != nil {
		return fmt.Errorf("rename team: %w", err)
	}

	return nil
}

// DeleteTeam is owner-only (I1); memberships cascade.
func (r *TeamService) DeleteTeam(user *models.User, team *models.Team) error {
	if !IsOwner(team, user) {
		return ErrTeamForbidden
	}

	// Members are collected first: team_user rows cascade with the team (M11-1).
	var memberships []models.TeamUser
	_ = facades.Orm().Query().Where("team_id", team.ID).Get(&memberships)

	// The team's API tokens die with it — the FK forbids dangling team_id (I15).
	if err := NewApiTokenService().RevokeForTeam(team.ID); err != nil {
		return err
	}

	if _, err := facades.Orm().Query().Where("id", team.ID).Delete(&models.Team{}); err != nil {
		return fmt.Errorf("delete team: %w", err)
	}

	for _, membership := range memberships {
		if member := userByID(membership.UserID); member != nil {
			notify(member, "team.deleted", map[string]string{"team": team.Name}, nil)
		}
	}

	if user.CurrentTeamID == team.ID {
		user.CurrentTeamID = 0
		if next := r.ResolveCurrentTeam(user); next != nil {
			user.CurrentTeamID = next.ID
		}
		if err := facades.Orm().Query().Save(user); err != nil {
			return fmt.Errorf("reset current team: %w", err)
		}
	}

	return nil
}

// SwitchTeam remembers the last team for redirects (D6).
func (r *TeamService) SwitchTeam(user *models.User, team *models.Team) error {
	if !IsMember(team, user) {
		return ErrTeamNotFound
	}

	user.CurrentTeamID = team.ID
	if err := facades.Orm().Query().Save(user); err != nil {
		return fmt.Errorf("switch team: %w", err)
	}

	return nil
}

// ResolveCurrentTeam lazily repairs a dangling current_team_id (§5): valid team → first team → nil.
func (r *TeamService) ResolveCurrentTeam(user *models.User) *models.Team {
	if user.CurrentTeamID != 0 {
		var team models.Team
		if err := facades.Orm().Query().Where("id", user.CurrentTeamID).FirstOrFail(&team); err == nil && IsMember(&team, user) {
			return &team
		}
	}

	return r.firstTeam(user)
}

func (r *TeamService) firstTeam(user *models.User) *models.Team {
	var memberships []models.TeamUser
	if err := facades.Orm().Query().Where("user_id", user.ID).OrderBy("id").Get(&memberships); err != nil || len(memberships) == 0 {
		return nil
	}

	var team models.Team
	if err := facades.Orm().Query().Where("id", memberships[0].TeamID).FirstOrFail(&team); err != nil {
		return nil
	}

	return &team
}

// SetPermissions changes a member's flags — owner only, never on the owner's row (I1).
func (r *TeamService) SetPermissions(user *models.User, team *models.Team, member *models.User, permissions Permissions) error {
	if !IsOwner(team, user) {
		return ErrTeamForbidden
	}
	if IsOwner(team, member) {
		return ErrTeamOwnerProtected
	}

	result, err := facades.Orm().Query().Exec(
		"UPDATE team_user SET permissions = ? WHERE team_id = ? AND user_id = ?",
		PermissionsJSON(permissions), team.ID, member.ID,
	)
	if err != nil {
		return fmt.Errorf("set permissions: %w", err)
	}
	if result.RowsAffected == 0 {
		return ErrTeamNotFound
	}

	notify(member, "permissions.changed", map[string]string{"team": team.Name},
		map[string]any{"url": fmt.Sprintf("/teams/%d/dashboard", team.ID)})

	return nil
}

// RemoveMember needs owner or manage_members; the owner is never removable (I1, I2).
func (r *TeamService) RemoveMember(user *models.User, team *models.Team, member *models.User) error {
	if IsOwner(team, member) {
		return ErrTeamOwnerProtected
	}
	if !PermissionsFor(team, user).Can("manage_members") {
		return ErrTeamForbidden
	}

	if err := r.dropMembership(team, member); err != nil {
		return err
	}

	notify(member, "member.removed", map[string]string{"team": team.Name}, nil)

	return nil
}

// LeaveTeam lets any non-owner quit on their own (I2).
func (r *TeamService) LeaveTeam(user *models.User, team *models.Team) error {
	if IsOwner(team, user) {
		return ErrTeamOwnerProtected
	}

	if err := r.dropMembership(team, user); err != nil {
		return err
	}

	name := user.Name
	if name == "" {
		name = user.Email
	}
	if owner := userByID(team.OwnerID); owner != nil {
		notify(owner, "member.left", map[string]string{"name": name, "team": team.Name},
			map[string]any{"url": fmt.Sprintf("/teams/%d/settings/members", team.ID)})
	}

	return nil
}

func (r *TeamService) dropMembership(team *models.Team, member *models.User) error {
	if _, err := facades.Orm().Query().
		Where("team_id", team.ID).Where("user_id", member.ID).
		Delete(&models.TeamUser{}); err != nil {
		return fmt.Errorf("drop membership: %w", err)
	}

	// Membership end auto-revokes the member's API tokens for this team (I15).
	if err := NewApiTokenService().RevokeForUser(member.ID, team.ID); err != nil {
		return err
	}

	if member.CurrentTeamID == team.ID {
		member.CurrentTeamID = 0
		if next := r.ResolveCurrentTeam(member); next != nil {
			member.CurrentTeamID = next.ID
		}
		if err := facades.Orm().Query().Save(member); err != nil {
			return fmt.Errorf("reset current team: %w", err)
		}
	}

	return nil
}
