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
	raw, err := s.invites.Invite(s.owner, s.team, "Budi@Example.com ", services.RoleEditor)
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

func (s *InvitationServiceTestSuite) TestAcceptSingleUseAndCopiesRole() {
	raw, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.RoleViewer)
	s.Nil(err)

	budi := s.invitee("budi@example.com")
	team, err := s.invites.Accept(budi, raw)
	s.Nil(err)
	s.Equal(s.team.ID, team.ID)

	var membership models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).Where("user_id", budi.ID).FirstOrFail(&membership))
	s.Equal(services.RoleViewer, membership.Role)
	s.Equal(services.Permissions{}, services.RolePermissions(membership.Role))
	s.Equal(s.team.ID, budi.CurrentTeamID)

	_, err = s.invites.Accept(budi, raw)
	s.Equal(services.ErrInvitationUsed, err)
}

func (s *InvitationServiceTestSuite) TestAcceptExpired() {
	raw, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
	s.Nil(err)

	s.Nil(s.expireInvitations())

	budi := s.invitee("budi@example.com")
	_, err = s.invites.Accept(budi, raw)
	s.Equal(services.ErrInvitationExpired, err)
}

func (s *InvitationServiceTestSuite) TestRevokeInvalidatesToken() {
	raw, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
	s.Nil(err)

	var invitation models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).FirstOrFail(&invitation))
	s.Nil(s.invites.Revoke(s.owner, s.team, &invitation))

	budi := s.invitee("budi@example.com")
	_, err = s.invites.Accept(budi, raw)
	s.Equal(services.ErrInvitationNotFound, err)
}

func (s *InvitationServiceTestSuite) TestDuplicatePendingInviteRejected() {
	_, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
	s.Nil(err)

	_, err = s.invites.Invite(s.owner, s.team, "BUDI@example.com", services.RoleEditor)
	s.Equal(services.ErrInvitationPending, err)

	s.Nil(s.expireInvitations())

	_, err = s.invites.Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
	s.Nil(err)
}

func (s *InvitationServiceTestSuite) TestAcceptEmailMismatch() {
	raw, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
	s.Nil(err)

	citra := s.invitee("citra@example.com")
	_, err = s.invites.Accept(citra, raw)
	s.Equal(services.ErrInvitationEmailMismatch, err)

	budi := s.invitee("budi@example.com")
	_, err = s.invites.Accept(budi, raw)
	s.Nil(err)
}

func (s *InvitationServiceTestSuite) TestCapCountsPendingInvites() {
	// The owner does not take a seat: five people can be invited (D3, I4).
	for _, email := range []string{"a@example.com", "b@example.com", "c@example.com", "d@example.com", "f@example.com"} {
		_, err := s.invites.Invite(s.owner, s.team, email, services.RoleEditor)
		s.Nil(err)
	}

	s.Equal(int64(services.TeamInviteLimit()), s.invites.SlotsUsed(s.team))

	_, err := s.invites.Invite(s.owner, s.team, "e@example.com", services.RoleEditor)
	s.Equal(services.ErrTeamMemberLimit, err)

	var invitation models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("email", "a@example.com").FirstOrFail(&invitation))
	s.Nil(s.invites.Revoke(s.owner, s.team, &invitation))

	_, err = s.invites.Invite(s.owner, s.team, "e@example.com", services.RoleEditor)
	s.Nil(err)
}

func (s *InvitationServiceTestSuite) TestInviteRequiresManageMembers() {
	member := s.invitee("budi@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: s.team.ID,
		UserID: member.ID,
		Role:   services.RoleEditor,
	}))

	_, err := s.invites.Invite(member, s.team, "citra@example.com", services.RoleEditor)
	s.Equal(services.ErrTeamForbidden, err)

	manager := s.invitee("citra@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: s.team.ID,
		UserID: manager.ID,
		Role:   services.RoleAdmin,
	}))

	_, err = s.invites.Invite(manager, s.team, "dodi@example.com", services.RoleEditor)
	s.Nil(err)

	// Admins cannot hand out admin — only the owner can (no privilege escalation).
	_, err = s.invites.Invite(manager, s.team, "eka@example.com", services.RoleAdmin)
	s.Equal(services.ErrTeamForbidden, err)
	_, err = s.invites.Invite(s.owner, s.team, "eka@example.com", services.RoleAdmin)
	s.Nil(err)

	_, err = s.invites.Invite(s.owner, s.team, "fajar@example.com", services.RoleOwner)
	s.Equal(services.ErrTeamInvalidRole, err)
}

// D3: a user in another team can be neither invited nor accept.
func (s *InvitationServiceTestSuite) TestOneTeamPerUser() {
	raw, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
	s.Nil(err)

	budi := s.invitee("budi@example.com")
	_, err = services.NewTeamService().CreateTeam(budi, "Budi's own")
	s.Nil(err)

	// Becoming a team head voids the pending invitation (D3).
	_, err = s.invites.Accept(budi, raw)
	s.Equal(services.ErrInvitationNotFound, err)

	_, err = s.invites.Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
	s.NotNil(err)

	s.invitee("citra@example.com")
	citra, err := services.FindUserByEmail("citra@example.com")
	s.Nil(err)
	_, err = services.NewTeamService().CreateTeam(citra, "Citra's own")
	s.Nil(err)
	_, err = s.invites.Invite(s.owner, s.team, "citra@example.com", services.RoleEditor)
	s.Equal(services.ErrInvitationInOtherTeam, err)
}

// D3: declining frees the seat and tells the inviter (M11-1).
func (s *InvitationServiceTestSuite) TestDeclineDropsInviteAndNotifiesInviter() {
	raw, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
	s.Nil(err)

	_, err = s.invites.Decline(raw)
	s.Nil(err)

	s.False(s.invites.HasPendingForEmail("budi@example.com"))
	s.Equal(int64(0), s.invites.SlotsUsed(s.team))

	var notification models.Notification
	s.Nil(facades.Orm().Query().
		Where("user_id", s.owner.ID).Where("type", "invite.declined").
		FirstOrFail(&notification))
}

// I3: an expired link is dead for declining too; the row stays for a resend.
func (s *InvitationServiceTestSuite) TestDeclineExpiredRejected() {
	raw, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
	s.Nil(err)
	s.Nil(s.expireInvitations())

	_, err = s.invites.Decline(raw)
	s.ErrorIs(err, services.ErrInvitationExpired)

	count, _ := facades.Orm().Query().Model(&models.TeamInvitation{}).Where("email", "budi@example.com").Count()
	s.Equal(int64(1), count)
}

// D3: becoming a head user drops expired invites without a false "declined".
func (s *InvitationServiceTestSuite) TestCancelPendingSkipsNotifyForExpired() {
	_, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
	s.Nil(err)
	s.Nil(s.expireInvitations())

	s.invites.CancelPendingForEmail("budi@example.com")

	count, _ := facades.Orm().Query().Model(&models.TeamInvitation{}).Where("email", "budi@example.com").Count()
	s.Equal(int64(0), count)
	notified, _ := facades.Orm().Query().Model(&models.Notification{}).
		Where("user_id", s.owner.ID).Where("type", "invite.declined").Count()
	s.Equal(int64(0), notified)
}

// I4: an expired invitation frees its seat, so resending it must fit the cap.
func (s *InvitationServiceTestSuite) TestResendExpiredRespectsCap() {
	_, err := s.invites.Invite(s.owner, s.team, "old@example.com", services.RoleEditor)
	s.Nil(err)
	s.Nil(s.expireInvitations())

	for _, email := range []string{"a@example.com", "b@example.com", "c@example.com", "d@example.com", "f@example.com"} {
		_, err := s.invites.Invite(s.owner, s.team, email, services.RoleEditor)
		s.Nil(err)
	}

	var invitation models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("email", "old@example.com").FirstOrFail(&invitation))
	_, err = s.invites.Resend(s.owner, s.team, &invitation)
	s.Equal(services.ErrTeamMemberLimit, err)
}

func (s *InvitationServiceTestSuite) TestResendRotatesToken() {
	raw, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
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
	_, err := facades.Orm().Query().Table("team_invitations").
		Where("team_id = ?", s.team.ID).
		Update("expires_at", carbon.NewDateTime(carbon.Now().AddHours(-1)))

	return err
}
