package unit

import (
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/tests"
)

type InvitationServiceTestSuite struct {
	suite.Suite
	tests.TestCase
	invites *services.InvitationService
	owner   *models.User
	team    *models.Team
}

func TestInvitationServiceTestSuite(t *testing.T) {
	suite.Run(t, new(InvitationServiceTestSuite))
}

func (s *InvitationServiceTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.invites = services.NewInvitationService()

	s.owner = &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Ayu", Email: "ayu@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(s.owner))

	team, err := services.NewTeamService().CreateTeam(s.owner, "Acme")
	s.Nil(err)
	s.team = team
}

func (s *InvitationServiceTestSuite) invitee(email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: email, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *InvitationServiceTestSuite) TestInviteStoresHashedTokenOnly() {
	raw, err := s.invites.Invite(s.owner, s.team, "Budi@Example.com ", services.DefaultPermissions())
	s.Nil(err)
	s.NotEmpty(raw)

	var invitation models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).FirstOrFail(&invitation))
	s.Equal("budi@example.com", invitation.Email)
	s.Equal(support.HashToken(raw), invitation.TokenHash)
	s.NotEqual(raw, invitation.TokenHash)
	s.Nil(invitation.AcceptedAt)
	s.Equal(s.owner.ID, invitation.InvitedBy)
	s.True(invitation.ExpiresAt.Gt(carbon.Now().AddHours(167)))
	s.True(invitation.ExpiresAt.Lt(carbon.Now().AddHours(169)))
}

func (s *InvitationServiceTestSuite) TestAcceptSingleUseAndCopiesPermissions() {
	raw, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.Permissions{
		ManageProjects: true, ManageMembers: true,
	})
	s.Nil(err)

	budi := s.invitee("budi@example.com")
	team, err := s.invites.Accept(budi, raw)
	s.Nil(err)
	s.Equal(s.team.ID, team.ID)

	var membership models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).Where("user_id", budi.ID).FirstOrFail(&membership))
	flags := services.ParsePermissions(membership.Permissions)
	s.True(flags.Can("manage_projects"))
	s.True(flags.Can("manage_members"))
	s.False(flags.Can("manage_settings"))

	_, err = s.invites.Accept(budi, raw)
	s.Equal(services.ErrInvitationUsed, err)
}

func (s *InvitationServiceTestSuite) TestAcceptExpired() {
	raw, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.DefaultPermissions())
	s.Nil(err)

	s.Nil(s.expireInvitations())

	budi := s.invitee("budi@example.com")
	_, err = s.invites.Accept(budi, raw)
	s.Equal(services.ErrInvitationExpired, err)
}

func (s *InvitationServiceTestSuite) TestRevokeInvalidatesToken() {
	raw, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.DefaultPermissions())
	s.Nil(err)

	var invitation models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).FirstOrFail(&invitation))
	s.Nil(s.invites.Revoke(s.owner, s.team, &invitation))

	budi := s.invitee("budi@example.com")
	_, err = s.invites.Accept(budi, raw)
	s.Equal(services.ErrInvitationNotFound, err)
}

func (s *InvitationServiceTestSuite) TestDuplicatePendingInviteRejected() {
	_, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.DefaultPermissions())
	s.Nil(err)

	_, err = s.invites.Invite(s.owner, s.team, "BUDI@example.com", services.DefaultPermissions())
	s.Equal(services.ErrInvitationPending, err)

	s.Nil(s.expireInvitations())

	_, err = s.invites.Invite(s.owner, s.team, "budi@example.com", services.DefaultPermissions())
	s.Nil(err)
}

func (s *InvitationServiceTestSuite) TestAcceptEmailMismatch() {
	raw, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.DefaultPermissions())
	s.Nil(err)

	citra := s.invitee("citra@example.com")
	_, err = s.invites.Accept(citra, raw)
	s.Equal(services.ErrInvitationEmailMismatch, err)

	budi := s.invitee("budi@example.com")
	_, err = s.invites.Accept(budi, raw)
	s.Nil(err)
}

func (s *InvitationServiceTestSuite) TestCapCountsPendingInvites() {
	for _, email := range []string{"a@example.com", "b@example.com", "c@example.com", "d@example.com"} {
		_, err := s.invites.Invite(s.owner, s.team, email, services.DefaultPermissions())
		s.Nil(err)
	}

	s.Equal(int64(services.TeamMemberLimit), s.invites.SlotsUsed(s.team))

	_, err := s.invites.Invite(s.owner, s.team, "e@example.com", services.DefaultPermissions())
	s.Equal(services.ErrTeamMemberLimit, err)

	var invitation models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("email", "a@example.com").FirstOrFail(&invitation))
	s.Nil(s.invites.Revoke(s.owner, s.team, &invitation))

	_, err = s.invites.Invite(s.owner, s.team, "e@example.com", services.DefaultPermissions())
	s.Nil(err)
}

func (s *InvitationServiceTestSuite) TestInviteRequiresManageMembers() {
	member := s.invitee("budi@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID:      s.team.ID,
		UserID:      member.ID,
		Permissions: services.PermissionsJSON(services.DefaultPermissions()),
	}))

	_, err := s.invites.Invite(member, s.team, "citra@example.com", services.DefaultPermissions())
	s.Equal(services.ErrTeamForbidden, err)

	manager := s.invitee("citra@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID:      s.team.ID,
		UserID:      manager.ID,
		Permissions: services.PermissionsJSON(services.Permissions{ManageMembers: true}),
	}))

	_, err = s.invites.Invite(manager, s.team, "dodi@example.com", services.DefaultPermissions())
	s.Nil(err)
}

func (s *InvitationServiceTestSuite) TestResendRotatesToken() {
	raw, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.DefaultPermissions())
	s.Nil(err)

	var invitation models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).FirstOrFail(&invitation))

	refreshed, err := s.invites.Resend(s.owner, s.team, &invitation)
	s.Nil(err)
	s.NotEqual(raw, refreshed)

	budi := s.invitee("budi@example.com")
	_, err = s.invites.Accept(budi, raw)
	s.Equal(services.ErrInvitationNotFound, err)

	team, err := s.invites.Accept(budi, refreshed)
	s.Nil(err)
	s.Equal(s.team.ID, team.ID)

	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).FirstOrFail(&invitation))
	_, err = s.invites.Resend(s.owner, s.team, &invitation)
	s.Equal(services.ErrInvitationUsed, err)
}

func (s *InvitationServiceTestSuite) expireInvitations() error {
	_, err := facades.Orm().Query().Exec(
		"UPDATE team_invitations SET expires_at = ? WHERE team_id = ?",
		carbon.NewDateTime(carbon.Now().AddHours(-1)), s.team.ID,
	)

	return err
}
