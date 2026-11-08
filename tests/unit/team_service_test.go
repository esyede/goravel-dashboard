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

func (s *TeamServiceTestSuite) member(email string, permissions services.Permissions) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: email, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID:      s.team.ID,
		UserID:      user.ID,
		Permissions: services.PermissionsJSON(permissions),
	}))

	return user
}

func (s *TeamServiceTestSuite) TestCreateTeamMakesOwnerAllTrue() {
	s.True(services.IsOwner(s.team, s.owner))
	s.Equal(s.team.ID, s.owner.CurrentTeamID)

	flags := services.PermissionsFor(s.team, s.owner)
	s.Equal(services.AllPermissions(), flags)
}

func (s *TeamServiceTestSuite) TestRenameGatedByManageSettings() {
	member := s.member("budi@example.com", services.DefaultPermissions())
	s.Equal(services.ErrTeamForbidden, s.teams.RenameTeam(member, s.team, "Renamed"))

	manager := s.member("citra@example.com", services.Permissions{ManageSettings: true})
	s.Nil(s.teams.RenameTeam(manager, s.team, "Renamed"))

	var renamed models.Team
	s.Nil(facades.Orm().Query().Where("id", s.team.ID).FirstOrFail(&renamed))
	s.Equal("Renamed", renamed.Name)
}

func (s *TeamServiceTestSuite) TestDeleteOwnerOnlyAndCascades() {
	member := s.member("budi@example.com", services.AllPermissions())
	s.Equal(services.ErrTeamForbidden, s.teams.DeleteTeam(member, s.team))

	s.Nil(s.teams.DeleteTeam(s.owner, s.team))

	total, err := facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", s.team.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)
}

func (s *TeamServiceTestSuite) TestSetPermissionsOwnerOnlyAndOwnerLocked() {
	member := s.member("budi@example.com", services.DefaultPermissions())
	manager := s.member("citra@example.com", services.Permissions{ManageMembers: true})

	s.Equal(services.ErrTeamForbidden, s.teams.SetPermissions(manager, s.team, member, services.AllPermissions()))
	s.Equal(services.ErrTeamForbidden, s.teams.SetPermissions(member, s.team, member, services.AllPermissions()))

	s.Nil(s.teams.SetPermissions(s.owner, s.team, member, services.Permissions{ManageMembers: true}))
	flags := services.PermissionsFor(s.team, member)
	s.True(flags.Can("manage_members"))
	s.False(flags.Can("manage_projects"))

	s.Equal(services.ErrTeamOwnerProtected, s.teams.SetPermissions(s.owner, s.team, s.owner, services.Permissions{}))
}

func (s *TeamServiceTestSuite) TestRemoveMemberRules() {
	plain := s.member("budi@example.com", services.DefaultPermissions())
	manager := s.member("citra@example.com", services.Permissions{ManageMembers: true})

	s.Equal(services.ErrTeamForbidden, s.teams.RemoveMember(plain, s.team, manager))
	s.Equal(services.ErrTeamOwnerProtected, s.teams.RemoveMember(s.owner, s.team, s.owner))
	s.Equal(services.ErrTeamOwnerProtected, s.teams.RemoveMember(manager, s.team, s.owner))

	s.Nil(s.teams.RemoveMember(manager, s.team, plain))

	total, err := facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", s.team.ID).Where("user_id", plain.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)
}

func (s *TeamServiceTestSuite) TestLeaveTeamRemovesMembershipAndResetsCurrent() {
	member := s.member("budi@example.com", services.DefaultPermissions())
	s.Nil(s.teams.SwitchTeam(member, s.team))
	s.Equal(s.team.ID, member.CurrentTeamID)

	s.Equal(services.ErrTeamOwnerProtected, s.teams.LeaveTeam(s.owner, s.team))

	s.Nil(s.teams.LeaveTeam(member, s.team))

	total, err := facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", s.team.ID).Where("user_id", member.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)
	s.Equal(uint(0), member.CurrentTeamID)
}

func (s *TeamServiceTestSuite) TestResolveCurrentTeamFallback() {
	member := s.member("budi@example.com", services.DefaultPermissions())

	s.Nil(s.teams.SwitchTeam(member, s.team))
	s.Equal(s.team.ID, s.teams.ResolveCurrentTeam(member).ID)

	member.CurrentTeamID = 99999
	s.Equal(s.team.ID, s.teams.ResolveCurrentTeam(member).ID)

	s.Nil(s.teams.LeaveTeam(member, s.team))
	s.Nil(s.teams.ResolveCurrentTeam(member))
}

func (s *TeamServiceTestSuite) TestSwitchTeamRequiresMembership() {
	stranger := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Dodi", Email: "dodi@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(stranger))

	s.Equal(services.ErrTeamNotFound, s.teams.SwitchTeam(stranger, s.team))
}
