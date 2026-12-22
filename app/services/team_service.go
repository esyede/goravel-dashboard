package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/http"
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
	ErrTeamLimitReached   = errors.New("team.limit_reached")
	ErrTeamOpenPayment    = errors.New("team.open_payment")
)

// TeamService owns every team rule (I1–I2) so controllers never re-implement them.
type TeamService struct {
}

func NewTeamService() *TeamService {
	return &TeamService{}
}

// TeamOf returns the team the user works in (see TeamAndRoleOf), nil when none.
func TeamOf(user *models.User) *models.Team {
	team, _ := TeamAndRoleOf(user)

	return team
}

// TeamAndRoleOf is the team the user works in and their role there: the
// current one while they still belong to it, else the first they joined (D3).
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
		Where("team_user.user_id = ?", user.ID).
		OrderByRaw(fmt.Sprintf("CASE WHEN team_user.team_id = %d THEN 0 ELSE 1 END, team_user.id", user.CurrentTeamID)).
		Limit(1).Get(&rows); err != nil || len(rows) == 0 {
		return nil, ""
	}
	team := rows[0].Team
	if IsOwner(&team, user) {
		return &team, RoleOwner
	}

	return &team, rows[0].MemberRole
}

// TeamsOf lists every team the user owns or belongs to, by name.
func TeamsOf(user *models.User) []models.Team {
	teams, _ := ListTeamsOf(user)

	return teams
}

// ListTeamsOf is TeamsOf with the read error.
func ListTeamsOf(user *models.User) ([]models.Team, error) {
	var teams []models.Team
	if user == nil {
		return teams, nil
	}
	if err := facades.Orm().Query().
		Where("id IN (SELECT team_id FROM team_user WHERE user_id = ?)", user.ID).
		OrderByRaw("LOWER(name), id").Get(&teams); err != nil {
		return nil, err
	}

	return teams, nil
}

// HasTeam reports whether the user already owns or belongs to a team.
func HasTeam(user *models.User) bool {
	total, err := facades.Orm().Query().Model(&models.TeamUser{}).Where("user_id", user.ID).Count()

	return err != nil || total > 0
}

// CanCreateTeam reports whether the user may start another team: the teams
// they own stay under limits.teams_per_user (joined teams do not count).
func CanCreateTeam(user *models.User) bool {
	return ownedTeams(facades.Orm().Query(), user) < int64(NewSettingsService().Int(nil, "limits.teams_per_user"))
}

// CanJoinTeam reports whether the user may join another team by invitation:
// the teams they belong to without owning stay under
// limits.teams_joined_per_user.
func CanJoinTeam(user *models.User) bool {
	return joinedTeams(facades.Orm().Query(), user) < int64(NewSettingsService().Int(nil, "limits.teams_joined_per_user"))
}

// UnderTeamLimit is CanCreateTeam for a caller that already counted the
// teams the user owns.
func UnderTeamLimit(ctx http.Context, owned int) bool {
	return owned < NewSettingsService().Int(ctx, "limits.teams_per_user")
}

func joinedTeams(query orm.Query, user *models.User) int64 {
	memberships, err := query.Model(&models.TeamUser{}).Where("user_id", user.ID).Count()
	if err != nil {
		return math.MaxInt64
	}
	owned, err := query.Model(&models.Team{}).Where("owner_id", user.ID).Count()
	if err != nil {
		return math.MaxInt64
	}

	return memberships - owned
}

func ownedTeams(query orm.Query, user *models.User) int64 {
	total, err := query.Model(&models.Team{}).Where("owner_id", user.ID).Count()
	if err != nil {
		return math.MaxInt64
	}

	return total
}

// AutoCreateTeam creates the user's default team right after onboarding (D2).
// It stays out of the way of invitations (D3): an invitee joins someone else's
// team by link and never gets a team of their own here.
func (r *TeamService) AutoCreateTeam(user *models.User) (*models.Team, error) {
	// An unnamed account is still inside onboarding (D2): the team belongs to
	// CompleteOnboarding, where the name is known.
	name, ok := autoTeamName(user)
	if !ok {
		return nil, nil
	}

	return r.createTeam(user, name, true)
}

// autoTeamName is the name of the team a set-up account gets (D2); false
// when it gets none.
func autoTeamName(user *models.User) (string, bool) {
	if user.Name == "" || HasTeam(user) || NewInvitationService().HasPendingForEmail(user.Email) {
		return "", false
	}

	name := facades.Lang(context.Background()).Get("team.default_name", translationcontract.Option{
		Locale:  user.Locale,
		Replace: map[string]string{"name": user.Name},
	})
	if strings.TrimSpace(name) == "" {
		name = user.Name
	}

	return name, true
}

// createAutoTeamIn gives an account registered inside tx its team in the
// same transaction: a failure in between would leave an account no later
// step gives a team (its link is spent).
func createAutoTeamIn(tx orm.Query, user *models.User) (*models.Team, error) {
	name, ok := autoTeamName(user)
	if !ok {
		return nil, nil
	}
	team, err := createTeamIn(tx, user, name, true)
	if errors.Is(err, ErrTeamLimitReached) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	user.CurrentTeamID = team.ID

	return team, nil
}

// CreateTeam makes the actor the head user (D11) of a new team, their
// current one, while they own fewer than limits.teams_per_user.
func (r *TeamService) CreateTeam(user *models.User, name string) (*models.Team, error) {
	return r.createTeam(user, name, false)
}

// createTeam checks the limit under the user's row lock, so a double submit
// cannot start two teams (it gets the first one back); first also refuses
// anyone already in a team.
func (r *TeamService) createTeam(user *models.User, name string, first bool) (*models.Team, error) {
	var team *models.Team
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		var err error
		team, err = createTeamIn(tx, user, name, first)
		return err
	})
	if err != nil {
		return nil, err
	}
	user.CurrentTeamID = team.ID

	return team, nil
}

func createTeamIn(tx orm.Query, user *models.User, name string, first bool) (*models.Team, error) {
	var locked models.User
	if err := tx.Where("id", user.ID).LockForUpdate().First(&locked); err != nil {
		return nil, fmt.Errorf("lock user: %w", err)
	}
	if !first {
		var earlier models.Team
		if err := tx.Where("owner_id", user.ID).Where("name", name).Where("created_at >= ?", doubleSubmitSince()).
			First(&earlier); err == nil && earlier.ID != 0 {
			return &earlier, nil
		}
	}
	if ownedTeams(tx, user) >= int64(NewSettingsService().Int(nil, "limits.teams_per_user")) {
		return nil, ErrTeamLimitReached
	}
	if first {
		joined, err := tx.Model(&models.TeamUser{}).Where("user_id", user.ID).Count()
		if err != nil || joined > 0 {
			return nil, ErrTeamLimitReached
		}
	}
	team := models.Team{Name: name, OwnerID: user.ID}
	if err := tx.Create(&team); err != nil {
		return nil, fmt.Errorf("create team: %w", err)
	}
	if err := tx.Create(&models.TeamUser{TeamID: team.ID, UserID: user.ID, Role: RoleOwner}); err != nil {
		return nil, fmt.Errorf("add owner: %w", err)
	}
	if _, err := tx.Model(&models.User{}).Where("id", user.ID).Update("current_team_id", team.ID); err != nil {
		return nil, fmt.Errorf("set current team: %w", err)
	}

	return &team, nil
}

// SwitchTo makes team the one /dashboard and the header open.
func (r *TeamService) SwitchTo(user *models.User, team *models.Team) error {
	if user.CurrentTeamID == team.ID {
		return nil
	}
	if _, err := facades.Orm().Query().Model(&models.User{}).Where("id", user.ID).Update("current_team_id", team.ID); err != nil {
		return fmt.Errorf("switch team: %w", err)
	}
	user.CurrentTeamID = team.ID

	return nil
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

// DeleteTeam is owner-only (I1); memberships and invitations cascade, and
// the team's invoices stay as the record. It is refused while a bill is
// unpaid or a payment is still open at the gateway (a canceled invoice's
// payment can still settle), so no money lands on a team that is gone.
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
		// Under the billing lock: a checkout meanwhile waits, then sees the team gone.
		if err := lockBilling(tx, team.ID); err != nil {
			return err
		}
		open, err := tx.Model(&models.Invoice{}).Where("team_id", team.ID).
			Where("status = ? OR (status <> ? AND transaction_expires_at > ?)", models.InvoiceUnpaid, models.InvoicePaid, carbon.NewDateTime(carbon.Now())).
			Exists()
		if err != nil {
			return fmt.Errorf("check open payments: %w", err)
		}
		if open {
			return ErrTeamOpenPayment
		}

		// The team's API tokens die with it — the FK forbids dangling team_id (I15).
		if _, err := tx.Where("team_id", team.ID).Delete(&models.ApiToken{}); err != nil {
			return fmt.Errorf("revoke team api tokens: %w", err)
		}

		// Zero rows: another request deleted it and told the members.
		deleted, err := tx.Where("id", team.ID).Delete(&models.Team{})
		if err != nil {
			return fmt.Errorf("delete team: %w", err)
		}
		if deleted.RowsAffected == 0 {
			return ErrTeamNotFound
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

	changed := false
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		// Read under the lock: a repeat of the same role (a double submit)
		// changes nothing and notifies no one.
		var row struct{ Role string }
		if err := tx.Table("team_user").Select("role").
			Where("team_id = ? AND user_id = ?", team.ID, member.ID).LockForUpdate().Scan(&row); err != nil {
			return fmt.Errorf("read role: %w", err)
		}
		if row.Role == "" {
			return ErrTeamNotFound
		}
		if row.Role == role {
			return nil
		}
		changed = true
		if _, err := tx.Table("team_user").
			Where("team_id = ? AND user_id = ?", team.ID, member.ID).
			Update(map[string]any{"role": role, "updated_at": carbon.NewDateTime(carbon.Now())}); err != nil {
			return fmt.Errorf("set role: %w", err)
		}
		// Tokens are minted only with manage_settings: a role without it must
		// not keep reading the team through tokens made under the old role.
		// Revoked with the role change, in one transaction.
		if !RolePermissions(role).ManageSettings {
			return revokeTeamTokens(tx, member.ID, team.ID)
		}
		return nil
	})
	if err != nil || !changed {
		return err
	}

	notify(member, "permissions.changed", map[string]string{"team": team.Name},
		map[string]any{"url": fmt.Sprintf("/teams/%d/dashboard", team.ID)})

	return nil
}

// RemoveMember: owner removes anyone, admins remove editors/viewers (I1, I2).
func (r *TeamService) RemoveMember(user *models.User, team *models.Team, member *models.User) error {
	if IsOwner(team, member) {
		return ErrTeamOwnerProtected
	}
	// The role is read under a lock, so a promotion committed meanwhile is
	// the one checked.
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		var row struct{ Role string }
		if err := tx.Table("team_user").Select("role").
			Where("team_id = ? AND user_id = ?", team.ID, member.ID).LockForUpdate().Scan(&row); err != nil {
			return fmt.Errorf("read role: %w", err)
		}
		if row.Role == "" {
			return ErrTeamNotFound
		}
		if !AllowsRole(AbilityManageMember, team, user, row.Role) {
			return ErrTeamForbidden
		}
		return r.dropMembership(tx, team, member)
	})
	if err != nil {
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

	err := facades.Orm().Transaction(func(tx orm.Query) error {
		return r.dropMembership(tx, team, user)
	})
	if err != nil {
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

func (r *TeamService) dropMembership(tx orm.Query, team *models.Team, member *models.User) error {
	// Zero rows: another request ended the membership and sent its notice.
	dropped, err := tx.Where("team_id", team.ID).Where("user_id", member.ID).Delete(&models.TeamUser{})
	if err != nil {
		return fmt.Errorf("drop membership: %w", err)
	}
	if dropped.RowsAffected == 0 {
		return ErrTeamNotFound
	}

	// Membership end auto-revokes the member's API tokens for this team (I15).
	if err := revokeTeamTokens(tx, member.ID, team.ID); err != nil {
		return err
	}
	// Their tasks wait for someone else; their own reminders stop.
	if err := unassignTasks(tx, team.ID, member.ID); err != nil {
		return err
	}
	if err := stopPersonalReminders(tx, team.ID, member.ID); err != nil {
		return err
	}

	// Filtered in SQL, not on the copy in memory: the member may have
	// switched to this team since it was read.
	if _, err := tx.Model(&models.User{}).Where("id", member.ID).Where("current_team_id", team.ID).
		Update("current_team_id", 0); err != nil {
		return fmt.Errorf("reset current team: %w", err)
	}
	if member.CurrentTeamID == team.ID {
		member.CurrentTeamID = 0
	}

	return nil
}
