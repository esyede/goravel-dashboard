package unit

import (
	"strconv"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/tests"
)

type NotificationServiceTestSuite struct {
	suite.Suite
	tests.TestCase
	notifications *services.NotificationService
	teams         *services.TeamService
	invites       *services.InvitationService
	owner         *models.User
	team          *models.Team
}

func TestNotificationServiceTestSuite(t *testing.T) {
	suite.Run(t, new(NotificationServiceTestSuite))
}

func (s *NotificationServiceTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.notifications = services.NewNotificationService()
	s.teams = services.NewTeamService()
	s.invites = services.NewInvitationService()

	s.owner = s.user("Ayu", "ayu@example.com")

	team, err := s.teams.CreateTeam(s.owner, "Acme")
	s.Nil(err)
	s.team = team
}

func (s *NotificationServiceTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *NotificationServiceTestSuite) rowsFor(user *models.User) []models.Notification {
	var rows []models.Notification
	s.Nil(facades.Orm().Query().Where("user_id", user.ID).OrderBy("id").Get(&rows))

	return rows
}

func (s *NotificationServiceTestSuite) TestNotifyStoresRowAndData() {
	member := s.user("Budi", "budi@example.com")

	s.Nil(s.notifications.Notify(member, "member.joined", "Title", "Body", map[string]any{"url": "/teams/1"}))

	rows := s.rowsFor(member)
	s.Len(rows, 1)
	s.Equal("member.joined", rows[0].Type)
	s.Equal("Title", rows[0].Title)
	s.Equal("Body", rows[0].Body)
	s.Nil(rows[0].ReadAt)
	s.Equal(map[string]any{"url": "/teams/1"}, support.NotificationData(rows[0].Data))
}

// Trigger: invite.received only for existing users.
func (s *NotificationServiceTestSuite) TestInviteReceivedTrigger() {
	invitee := s.user("Budi", "budi@example.com")

	_, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.DefaultPermissions())
	s.Nil(err)

	rows := s.rowsFor(invitee)
	s.Require().Len(rows, 1)
	s.Equal("invite.received", rows[0].Type)
	s.Contains(rows[0].Body, "Acme")
	s.Empty(s.rowsFor(s.owner))

	// Unknown emails have no inbox row to notify.
	_, err = s.invites.Invite(s.owner, s.team, "ghost@example.com", services.DefaultPermissions())
	s.Nil(err)
	s.Len(s.rowsFor(invitee), 1)
}

// Trigger: invite.accepted (inviter) + member.joined (owner) on accept.
func (s *NotificationServiceTestSuite) TestAcceptFiresInviteAcceptedAndMemberJoined() {
	raw, err := s.invites.Invite(s.owner, s.team, "budi@example.com", services.DefaultPermissions())
	s.Nil(err)

	budi := s.user("Budi", "budi@example.com")
	_, err = s.invites.Accept(budi, raw)
	s.Nil(err)

	rows := s.rowsFor(s.owner)
	s.Require().Len(rows, 2)
	s.Equal("invite.accepted", rows[0].Type)
	s.Contains(rows[0].Body, "Budi")
	s.Equal("member.joined", rows[1].Type)
	s.Equal("/teams/"+teamID(s.team)+"/dashboard", support.NotificationData(rows[0].Data)["url"])
	s.Empty(s.rowsFor(budi))
}

// Trigger: member.removed for the removed user.
func (s *NotificationServiceTestSuite) TestMemberRemovedTrigger() {
	member := s.user("Budi", "budi@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: s.team.ID, UserID: member.ID, Permissions: models.JSON(services.PermissionsJSON(services.DefaultPermissions()))}))
	s.Nil(s.teams.RemoveMember(s.owner, s.team, member))

	rows := s.rowsFor(member)
	s.Require().Len(rows, 1)
	s.Equal("member.removed", rows[0].Type)
	s.Contains(rows[0].Body, "Acme")
	s.Empty(support.NotificationData(rows[0].Data))
}

// Trigger: member.left for the owner.
func (s *NotificationServiceTestSuite) TestMemberLeftTrigger() {
	member := s.user("Budi", "budi@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: s.team.ID, UserID: member.ID, Permissions: models.JSON(services.PermissionsJSON(services.DefaultPermissions()))}))

	s.Nil(s.teams.LeaveTeam(member, s.team))

	rows := s.rowsFor(s.owner)
	s.Require().Len(rows, 1)
	s.Equal("member.left", rows[0].Type)
	s.Contains(rows[0].Body, "Budi")
	s.Empty(s.rowsFor(member))
}

// Trigger: permissions.changed for the member.
func (s *NotificationServiceTestSuite) TestPermissionsChangedTrigger() {
	member := s.user("Budi", "budi@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: s.team.ID, UserID: member.ID, Permissions: models.JSON(services.PermissionsJSON(services.DefaultPermissions()))}))

	s.Nil(s.teams.SetPermissions(s.owner, s.team, member, services.Permissions{ManageProjects: true, ManageMembers: true}))

	rows := s.rowsFor(member)
	s.Require().Len(rows, 1)
	s.Equal("permissions.changed", rows[0].Type)
	s.Equal("/teams/"+teamID(s.team)+"/dashboard", support.NotificationData(rows[0].Data)["url"])
	s.Empty(s.rowsFor(s.owner))
}

// Trigger: team.deleted for all members (I14 literal — owner included).
func (s *NotificationServiceTestSuite) TestTeamDeletedTrigger() {
	member := s.user("Budi", "budi@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: s.team.ID, UserID: member.ID, Permissions: models.JSON(services.PermissionsJSON(services.DefaultPermissions()))}))

	s.Nil(s.teams.DeleteTeam(s.owner, s.team))

	for _, user := range []*models.User{s.owner, member} {
		rows := s.rowsFor(user)
		s.Require().Len(rows, 1)
		s.Equal("team.deleted", rows[0].Type)
		s.Contains(rows[0].Body, "Acme")
	}
}

// Trigger: security.email_changed for the account itself.
func (s *NotificationServiceTestSuite) TestEmailChangedTrigger() {
	auth := services.NewAuthService()

	raw, err := auth.RequestEmailChange(s.owner, "baru@example.com")
	s.Nil(err)

	updated, err := auth.ConsumeEmailChange(raw, s.owner.ID)
	s.Nil(err)

	rows := s.rowsFor(&updated)
	s.Require().Len(rows, 1)
	s.Equal("security.email_changed", rows[0].Type)
	s.Contains(rows[0].Body, "baru@example.com")
	s.Equal("/settings/profile", support.NotificationData(rows[0].Data)["url"])
}

// Acceptance: unread count is correct after mark-read.
func (s *NotificationServiceTestSuite) TestUnreadCountAfterMarkRead() {
	member := s.user("Budi", "budi@example.com")
	for i := 0; i < 3; i++ {
		s.Nil(s.notifications.Notify(member, "member.joined", "T", "B", nil))
	}

	s.Equal(int64(3), s.notifications.UnreadCount(member))

	rows := s.rowsFor(member)
	read, err := s.notifications.MarkRead(member, rows[0].ID)
	s.Nil(err)
	s.NotNil(read.ReadAt)
	s.Equal(int64(2), s.notifications.UnreadCount(member))

	s.Nil(s.notifications.MarkAllRead(member))
	s.Equal(int64(0), s.notifications.UnreadCount(member))
}

// I14: rows of other users are never readable.
func (s *NotificationServiceTestSuite) TestMarkReadScopedToUser() {
	member := s.user("Budi", "budi@example.com")
	s.Nil(s.notifications.Notify(member, "member.joined", "T", "B", nil))

	rows := s.rowsFor(member)

	_, err := s.notifications.MarkRead(s.owner, rows[0].ID)
	s.ErrorIs(err, services.ErrNotificationNotFound)

	_, err = s.notifications.MarkRead(member, rows[0].ID)
	s.Nil(err)

	// Already read stays read and is a no-op success.
	fresh, err := s.notifications.MarkRead(member, rows[0].ID)
	s.Nil(err)
	s.NotNil(fresh.ReadAt)
}

func teamID(team *models.Team) string {
	return strconv.FormatUint(uint64(team.ID), 10)
}
