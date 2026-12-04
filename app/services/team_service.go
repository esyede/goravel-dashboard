package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/goravel/framework/contracts/database/orm"
	translationcontract "github.com/goravel/framework/contracts/translation"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
)

var (
	ErrTeamForbidden      = errors.New("team.forbidden")
	ErrTeamOwnerProtected = errors.New("team.owner_protected")
	ErrTeamNotFound       = errors.New("team.not_found")
	ErrTeamInvalidRole    = errors.New("team.invalid_role")
	ErrAlreadyInTeam      = errors.New("team.already_in_team")
)

// TeamService owns every team rule (I1–I2) so controllers never re-implement them.
type TeamService struct {
}

func NewTeamService() *TeamService {
	return &TeamService{}
}

// TeamOf returns the single team the user owns or belongs to (D3), nil when none.
func TeamOf(user *models.User) *models.Team {
	team, _ := TeamAndRoleOf(user)

	return team
}

// TeamAndRoleOf is TeamOf plus the user's role in it, from the same
// membership row (saves the separate RoleFor lookup on every page).
func TeamAndRoleOf(user *models.User) (*models.Team, string) {
	if user == nil {
		return nil, ""
	}

	// One query (it runs on every member page outside /teams/{team}).
	var rows []struct {
		models.Team
		MemberRole string
	}
	if err := facades.Orm().Query().Table("teams").Select("teams.*", "team_user.role AS member_role").
		Join("JOIN team_user ON team_user.team_id = teams.id").
		Where("team_user.user_id = ?", user.ID).Limit(1).Get(&rows); err != nil || len(rows) == 0 {
		return nil, ""
	}
	team := rows[0].Team
	if IsOwner(&team, user) {
		return &team, RoleOwner
	}

	return &team, rows[0].MemberRole
}

// HasTeam reports whether the user already owns or belongs to a team.
func HasTeam(user *models.User) bool {
	total, err := facades.Orm().Query().Model(&models.TeamUser{}).Where("user_id", user.ID).Count()

	return err != nil || total > 0
}

// AutoCreateTeam creates the user's default team right after onboarding (D2).
// It stays out of the way of invitations (D3): an invitee joins someone else's
// team by link and never gets a team of their own here.
func (r *TeamService) AutoCreateTeam(user *models.User) (*models.Team, error) {
	// An unnamed account is still inside onboarding (D2): the team belongs to
	// CompleteOnboarding, where the name is known.
	if user.Name == "" || HasTeam(user) || NewInvitationService().HasPendingForEmail(user.Email) {
		return nil, nil
	}

	name := facades.Lang(context.Background()).Get("team.default_name", translationcontract.Option{
		Locale:  user.Locale,
		Replace: map[string]string{"name": user.Name},
	})
	if strings.TrimSpace(name) == "" {
		name = user.Name
	}

	return r.CreateTeam(user, name)
}

// CreateTeam makes the actor the head user (D11). A user holds one team only (D3).
func (r *TeamService) CreateTeam(user *models.User, name string) (*models.Team, error) {
	if HasTeam(user) {
		return nil, ErrAlreadyInTeam
	}

	team := models.Team{
		Name:    name,
		OwnerID: user.ID,
	}

	err := facades.Orm().Transaction(func(tx orm.Query) error {
		if err := tx.Create(&team); err != nil {
			return fmt.Errorf("create team: %w", err)
		}

		// unique(team_user.user_id) closes the race between HasTeam and this insert.
		if err := tx.Create(&models.TeamUser{TeamID: team.ID, UserID: user.ID, Role: RoleOwner}); err != nil {
			return ErrAlreadyInTeam
		}
		if _, err := tx.Model(&models.User{}).Where("id", user.ID).Update("current_team_id", team.ID); err != nil {
			return fmt.Errorf("set current team: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	user.CurrentTeamID = team.ID

	// Becoming a team head voids any pending invitations (D3): they can never
	// be accepted now, so drop them and let the inviter know.
	NewInvitationService().CancelPendingForEmail(user.Email)

	return &team, nil
}

// RenameTeam needs owner or manage_settings (§5 matrix).
func (r *TeamService) RenameTeam(user *models.User, team *models.Team, name string) error {
	if !Allows(AbilityManageSettings, team, user) {
		return ErrTeamForbidden
	}

	team.Name = name
	if _, err := facades.Orm().Query().Model(&models.Team{}).Where("id", team.ID).Update("name", name); err != nil {
		return fmt.Errorf("rename team: %w", err)
	}

	return nil
}

// DeleteTeam is owner-only (I1); memberships and invitations cascade.
func (r *TeamService) DeleteTeam(user *models.User, team *models.Team) error {
	if !IsOwner(team, user) {
		return ErrTeamForbidden
	}

	// Members are collected first: team_user rows cascade with the team (M11-1).
	var members []models.User
	if err := facades.Orm().Query().Where("id IN (SELECT user_id FROM team_user WHERE team_id = ?)", team.ID).Get(&members); err != nil {
		facades.Log().Error(fmt.Sprintf("team %d members: %v", team.ID, err))
	}

	// One transaction: a token created meanwhile, or any failure, leaves
	// the team intact instead of a team without its tokens.
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		// The team's API tokens die with it — the FK forbids dangling team_id (I15).
		if _, err := tx.Where("team_id", team.ID).Delete(&models.ApiToken{}); err != nil {
			return fmt.Errorf("revoke team api tokens: %w", err)
		}

		if _, err := tx.Where("id", team.ID).Delete(&models.Team{}); err != nil {
			return fmt.Errorf("delete team: %w", err)
		}

		if _, err := tx.Table("users").
			Where("current_team_id = ?", team.ID).
			Update("current_team_id", nil); err != nil {
			return fmt.Errorf("reset current team: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}
	user.CurrentTeamID = 0

	for i := range members {
		notify(&members[i], "team.deleted", map[string]string{"team": team.Name}, nil)
	}

	return nil
}

// ResolveCurrentTeam returns the user's team for redirects (§6), nil when none.
func (r *TeamService) ResolveCurrentTeam(user *models.User) *models.Team {
	return TeamOf(user)
}

// SetRole changes a member's role — owner only, never on the owner's row (I1).
func (r *TeamService) SetRole(user *models.User, team *models.Team, member *models.User, role string) error {
	if !IsOwner(team, user) {
		return ErrTeamForbidden
	}
	if IsOwner(team, member) {
		return ErrTeamOwnerProtected
	}

	role = NormalizeRole(role)
	if role == "" {
		return ErrTeamInvalidRole
	}

	result, err := facades.Orm().Query().Table("team_user").
		Where("team_id = ? AND user_id = ?", team.ID, member.ID).
		Update(map[string]any{"role": role, "updated_at": carbon.NewDateTime(carbon.Now())})
	if err != nil {
		return fmt.Errorf("set role: %w", err)
	}
	// MySQL reports changed rows, not matched ones: a same-second repeat of
	// the same role affects 0 rows, so confirm membership before failing.
	if result.RowsAffected == 0 {
		exists, _ := facades.Orm().Query().Table("team_user").
			Where("team_id = ? AND user_id = ?", team.ID, member.ID).Exists()
		if !exists {
			return ErrTeamNotFound
		}
	}

	// Tokens are minted only with manage_settings: a role without it must
	// not keep reading the team through tokens made under the old role.
	if !RolePermissions(role).ManageSettings {
		if err := NewApiTokenService().RevokeForUser(member.ID, team.ID); err != nil {
			return err
		}
	}

	notify(member, "permissions.changed", map[string]string{"team": team.Name},
		map[string]any{"url": fmt.Sprintf("/teams/%d/dashboard", team.ID)})

	return nil
}

// RemoveMember: owner removes anyone, admins remove editors/viewers (I1, I2).
func (r *TeamService) RemoveMember(user *models.User, team *models.Team, member *models.User) error {
	role := RoleFor(team, member)
	if role == "" {
		return ErrTeamNotFound
	}
	if role == RoleOwner {
		return ErrTeamOwnerProtected
	}
	if !AllowsRole(AbilityManageMember, team, user, role) {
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
		if _, err := facades.Orm().Query().Model(&models.User{}).Where("id", member.ID).Where("current_team_id", team.ID).
			Update("current_team_id", 0); err != nil {
			return fmt.Errorf("reset current team: %w", err)
		}
	}

	return nil
}
