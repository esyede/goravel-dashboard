package unit

import (
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type TeamServiceTestSuite struct {
	suite.Suite
	tests.TestCase
	teams *services.TeamService
	owner *models.User
	team  *models.Team
}

func TestTeamServiceTestSuite(t *testing.T) {
	suite.Run(t, new(TeamServiceTestSuite))
}

func (s *TeamServiceTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.teams = services.NewTeamService()

	s.owner = &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Ayu", Email: "ayu@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(s.owner))

	team, err := s.teams.CreateTeam(s.owner, "Acme")
	s.Nil(err)
	s.team = team
}

func (s *TeamServiceTestSuite) member(email string, role string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: email, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: s.team.ID,
		UserID: user.ID,
		Role:   role,
	}))

	return user
}

func (s *TeamServiceTestSuite) TestCreateTeamMakesOwnerAllTrue() {
	s.True(services.IsOwner(s.team, s.owner))
	s.Equal(s.team.ID, s.owner.CurrentTeamID)
	s.Equal(services.RoleOwner, services.RoleFor(s.team, s.owner))

	flags := services.PermissionsFor(s.team, s.owner)
	s.Equal(services.AllPermissions(), flags)
}

// D2: a fresh head user gets their default team named in their locale.
func (s *TeamServiceTestSuite) TestAutoCreateTeamNamesItInUserLocale() {
	budi := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Budi", Email: "budi@example.com", Locale: "id"}
	s.Nil(facades.Orm().Query().Create(budi))

	team, err := s.teams.AutoCreateTeam(budi)
	s.Nil(err)
	s.Equal("Tim Budi", team.Name)
	s.Equal(team.ID, budi.CurrentTeamID)
}

// D3: an invitee stays teamless — the invitation decides instead.
func (s *TeamServiceTestSuite) TestAutoCreateTeamSkipsPendingInvitee() {
	_, err := services.NewInvitationService().Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
	s.Nil(err)

	budi := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Budi", Email: "budi@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(budi))

	team, err := s.teams.AutoCreateTeam(budi)
	s.Nil(err)
	s.Nil(team)
	s.False(services.HasTeam(budi))
}

// D2: an account still inside onboarding gets its team elsewhere — the name is
// unknown here.
func (s *TeamServiceTestSuite) TestAutoCreateTeamSkipsUnnamedUser() {
	unnamed := &models.User{Email: "baru@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(unnamed))

	team, err := s.teams.AutoCreateTeam(unnamed)
	s.Nil(err)
	s.Nil(team)
}

// D3: a member starts up to limits.teams_per_user teams; joined ones do not count.
func (s *TeamServiceTestSuite) TestTeamsPerUserLimit() {
	_, err := s.teams.CreateTeam(s.owner, "Second")
	s.Equal(services.ErrTeamLimitReached, err)
	s.False(services.CanCreateTeam(s.owner))

	member := s.member("budi@example.com", services.RoleEditor)
	own, err := s.teams.CreateTeam(member, "Budi's own")
	s.Nil(err)
	s.Equal(own.ID, services.TeamOf(member).ID)
	s.Len(services.TeamsOf(member), 2)

	s.Empty(services.NewSettingsService().Update(map[string]string{"limits.teams_per_user": "2"}))
	second, err := s.teams.CreateTeam(s.owner, "Second")
	s.Nil(err)
	s.Equal(second.ID, s.owner.CurrentTeamID)
	s.False(services.CanCreateTeam(s.owner))
}

// D6: the current team leads while the member still belongs to it, else
// the first team they joined.
func (s *TeamServiceTestSuite) TestTeamOfFollowsCurrentTeam() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"limits.teams_per_user": "2"}))
	second, err := s.teams.CreateTeam(s.owner, "Second")
	s.Nil(err)
	s.Equal(second.ID, services.TeamOf(s.owner).ID)

	s.Nil(s.teams.SwitchTo(s.owner, s.team))
	var stored models.User
	s.Nil(facades.Orm().Query().Where("id", s.owner.ID).First(&stored))
	s.Equal(s.team.ID, stored.CurrentTeamID)
	s.Equal(s.team.ID, services.TeamOf(&stored).ID)

	s.Nil(s.teams.DeleteTeam(s.owner, s.team))
	stored.CurrentTeamID = 0
	s.Equal(second.ID, services.TeamOf(&stored).ID)
}

func (s *TeamServiceTestSuite) TestRolePermissions() {
	s.Equal(services.AllPermissions(), services.RolePermissions(services.RoleAdmin))
	// Editors hold no flag yet: the role is kept for team modules to grant.
	s.Equal(services.Permissions{}, services.RolePermissions(services.RoleEditor))
	s.Equal(services.Permissions{}, services.RolePermissions(services.RoleViewer))
	s.Equal(services.Permissions{}, services.RolePermissions("root"))
	s.Equal("", services.NormalizeRole(services.RoleOwner))
	s.Equal(services.RoleAdmin, services.NormalizeRole(" Admin "))
}

func (s *TeamServiceTestSuite) TestRenameGatedByManageSettings() {
	member := s.member("budi@example.com", services.RoleEditor)
	s.Equal(services.ErrTeamForbidden, s.teams.RenameTeam(member, s.team, "Renamed"))

	manager := s.member("citra@example.com", services.RoleAdmin)
	s.Nil(s.teams.RenameTeam(manager, s.team, "Renamed"))

	var renamed models.Team
	s.Nil(facades.Orm().Query().Where("id", s.team.ID).FirstOrFail(&renamed))
	s.Equal("Renamed", renamed.Name)
}

func (s *TeamServiceTestSuite) TestDeleteOwnerOnlyAndCascades() {
	member := s.member("budi@example.com", services.RoleAdmin)
	s.Equal(services.ErrTeamForbidden, s.teams.DeleteTeam(member, s.team))

	s.Nil(s.teams.DeleteTeam(s.owner, s.team))

	total, err := facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", s.team.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)
	s.Nil(services.TeamOf(member))
	s.Nil(services.TeamOf(s.owner))
}

func (s *TeamServiceTestSuite) TestSetRoleOwnerOnlyAndOwnerLocked() {
	member := s.member("budi@example.com", services.RoleEditor)
	manager := s.member("citra@example.com", services.RoleAdmin)

	s.Equal(services.ErrTeamForbidden, s.teams.SetRole(manager, s.team, member, services.RoleAdmin))
	s.Equal(services.ErrTeamForbidden, s.teams.SetRole(member, s.team, member, services.RoleAdmin))
	s.Equal(services.ErrTeamInvalidRole, s.teams.SetRole(s.owner, s.team, member, services.RoleOwner))
	s.Equal(services.ErrTeamInvalidRole, s.teams.SetRole(s.owner, s.team, member, "superuser"))

	s.Nil(s.teams.SetRole(s.owner, s.team, member, services.RoleViewer))
	s.Equal(services.RoleViewer, services.RoleFor(s.team, member))
	s.False(services.PermissionsFor(s.team, member).Can("manage_members"))
	// The retired projects flag is simply unknown now.
	s.False(services.PermissionsFor(s.team, s.owner).Can("manage_projects"))

	s.Equal(services.ErrTeamOwnerProtected, s.teams.SetRole(s.owner, s.team, s.owner, services.RoleViewer))
}

// Losing manage_settings revokes the member's API tokens in that team.
func (s *TeamServiceTestSuite) TestDowngradeRevokesApiTokens() {
	manager := s.member("citra@example.com", services.RoleAdmin)
	token := models.ApiToken{UserID: manager.ID, TeamID: s.team.ID, Name: "ci", TokenHash: "h1"}
	s.Nil(facades.Orm().Query().Create(&token))

	// Still allowed: nothing revoked.
	s.Nil(s.teams.SetRole(s.owner, s.team, manager, services.RoleAdmin))
	s.Nil(facades.Orm().Query().Where("id", token.ID).FirstOrFail(&token))
	s.Nil(token.RevokedAt)

	s.Nil(s.teams.SetRole(s.owner, s.team, manager, services.RoleEditor))
	s.Nil(facades.Orm().Query().Where("id", token.ID).FirstOrFail(&token))
	s.NotNil(token.RevokedAt)
}

func (s *TeamServiceTestSuite) TestRemoveMemberRules() {
	plain := s.member("budi@example.com", services.RoleEditor)
	manager := s.member("citra@example.com", services.RoleAdmin)
	other := s.member("dodi@example.com", services.RoleAdmin)

	s.Equal(services.ErrTeamForbidden, s.teams.RemoveMember(plain, s.team, manager))
	s.Equal(services.ErrTeamOwnerProtected, s.teams.RemoveMember(s.owner, s.team, s.owner))
	s.Equal(services.ErrTeamOwnerProtected, s.teams.RemoveMember(manager, s.team, s.owner))
	// Admins cannot remove each other — only the owner can.
	s.Equal(services.ErrTeamForbidden, s.teams.RemoveMember(manager, s.team, other))

	s.Nil(s.teams.RemoveMember(manager, s.team, plain))
	s.Nil(s.teams.RemoveMember(s.owner, s.team, other))

	total, err := facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", s.team.ID).Where("user_id <> ?", s.owner.ID).Count()
	s.Nil(err)
	s.Equal(int64(1), total)
}

func (s *TeamServiceTestSuite) TestLeaveTeamRemovesMembershipAndResetsCurrent() {
	member := s.member("budi@example.com", services.RoleEditor)
	member.CurrentTeamID = s.team.ID
	s.Nil(facades.Orm().Query().Save(member))

	s.Equal(services.ErrTeamOwnerProtected, s.teams.LeaveTeam(s.owner, s.team))

	s.Nil(s.teams.LeaveTeam(member, s.team))

	total, err := facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", s.team.ID).Where("user_id", member.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)
	s.Equal(uint(0), member.CurrentTeamID)
}

func (s *TeamServiceTestSuite) TestResolveCurrentTeamFollowsMembership() {
	member := s.member("budi@example.com", services.RoleEditor)
	s.Equal(s.team.ID, s.teams.ResolveCurrentTeam(member).ID)

	// A dangling current_team_id never matters: membership decides (D3).
	member.CurrentTeamID = 99999
	s.Equal(s.team.ID, s.teams.ResolveCurrentTeam(member).ID)

	s.Nil(s.teams.LeaveTeam(member, s.team))
	s.Nil(s.teams.ResolveCurrentTeam(member))
}

func (s *TeamServiceTestSuite) TestTeamGateAbilities() {
	manager := s.member("citra@example.com", services.RoleAdmin)
	editor := s.member("budi@example.com", services.RoleEditor)
	viewer := s.member("dodi@example.com", services.RoleViewer)
	outsider := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Eko", Email: "eko@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(outsider))

	for _, ability := range []string{services.AbilityManageMembers, services.AbilityManageSettings} {
		s.True(services.Allows(ability, s.team, s.owner), ability)
		s.True(services.Allows(ability, s.team, manager), ability)
		s.False(services.Allows(ability, s.team, viewer), ability)
		s.False(services.Allows(ability, s.team, outsider), ability)
	}
	s.False(services.Allows(services.AbilityManageMembers, s.team, editor))
	s.False(services.Allows(services.AbilityManageSettings, s.team, editor))

	// Admins cannot hand out or manage the admin role (no self-escalation).
	s.True(services.AllowsRole(services.AbilityAssignRole, s.team, s.owner, services.RoleAdmin))
	s.False(services.AllowsRole(services.AbilityAssignRole, s.team, manager, services.RoleAdmin))
	s.True(services.AllowsRole(services.AbilityAssignRole, s.team, manager, services.RoleViewer))
	s.False(services.AllowsRole(services.AbilityManageMember, s.team, manager, services.RoleAdmin))
	s.True(services.AllowsRole(services.AbilityManageMember, s.team, manager, services.RoleEditor))
	s.False(services.AllowsRole(services.AbilityManageMember, s.team, s.owner, services.RoleOwner))
}

// A double submit of the new-team form starts one team.
func (s *TeamServiceTestSuite) TestDoubleSubmitCreatesOneTeam() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"limits.teams_per_user": "3"}))
	first, err := s.teams.CreateTeam(s.owner, "Second")
	s.Require().Nil(err)
	again, err := s.teams.CreateTeam(s.owner, "Second")
	s.Require().Nil(err)

	s.Equal(first.ID, again.ID)
	count, err := facades.Orm().Query().Model(&models.Team{}).Where("owner_id", s.owner.ID).Count()
	s.Nil(err)
	s.Equal(int64(2), count)
}

// Repeats (a double submit, two requests racing) change nothing more and
// notify no one again.
func (s *TeamServiceTestSuite) TestRepeatedMembershipChangesNotifyOnce() {
	member := s.member("budi@example.com", services.RoleEditor)
	notices := func(user *models.User, kind string) int64 {
		count, err := facades.Orm().Query().Model(&models.Notification{}).Where("user_id", user.ID).Where("type", kind).Count()
		s.Nil(err)
		return count
	}

	s.Nil(s.teams.SetRole(s.owner, s.team, member, services.RoleViewer))
	s.Nil(s.teams.SetRole(s.owner, s.team, member, services.RoleViewer))
	s.Equal(int64(1), notices(member, "permissions.changed"))

	stale := *member
	s.Nil(s.teams.LeaveTeam(member, s.team))
	s.Equal(services.ErrTeamNotFound, s.teams.LeaveTeam(&stale, s.team))
	s.Equal(int64(1), notices(s.owner, "member.left"))

	staleTeam := *s.team
	s.Nil(s.teams.DeleteTeam(s.owner, s.team))
	s.Equal(services.ErrTeamNotFound, s.teams.DeleteTeam(s.owner, &staleTeam))
}

// A second deletion of an account already gone reports it instead of
// passing as a fresh one (its mail and audit row would repeat).
func (s *TeamServiceTestSuite) TestDeletingAGoneAccount() {
	member := s.member("budi@example.com", services.RoleEditor)
	stale := *member
	users := services.NewUserService()

	s.Nil(users.Delete(member))
	s.ErrorIs(users.Delete(&stale), services.ErrUserGone)
}
