package feature

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/tests"
)

type InvitationFlowTestSuite struct {
	tests.FeatureSuite
	auth        *services.AuthService
	teams       *services.TeamService
	invitations *services.InvitationService
	owner       *models.User
	team        *models.Team
}

func TestInvitationFlowTestSuite(t *testing.T) {
	suite.Run(t, new(InvitationFlowTestSuite))
}

func (s *InvitationFlowTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.teams = services.NewTeamService()
	s.invitations = services.NewInvitationService()

	s.owner = &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Ayu", Email: "ayu@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(s.owner))

	team, err := s.teams.CreateTeam(s.owner, "Acme")
	s.Nil(err)
	s.team = team
}

func (s *InvitationFlowTestSuite) TestInviteEndToEnd() {
	s.Nil(facades.Orm().Query().Create(&models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Budi", Email: "budi@example.com", Locale: "en"}))
	cookie := s.MemberLogin("ayu@example.com")

	raw := s.inviteViaHTTP(cookie, "budi@example.com", services.RoleEditor)

	// Guest landing: team + invited email (M3-2).
	landing, err := s.Http(s.T()).Get("/invitations/" + raw)
	s.Nil(err)
	landing.AssertOk()
	s.Contains(s.Content(landing), `action="/invitations/`)
	s.Contains(s.Content(landing), "budi@example.com")
	s.Contains(s.Content(landing), "Acme")
	guest := s.SessionCookie(landing.Cookies())

	// Login returns to the invitation route (route intent preserved).
	magic, err := s.auth.RequestMagicLink("budi@example.com")
	s.Nil(err)

	consumed, err := s.Http(s.T()).WithCookie(guest).Post("/login/magic/"+magic, nil)
	s.Nil(err)
	consumed.AssertFound()
	s.Equal("/invitations/"+raw, consumed.Headers().Get("Location"))
	member := s.SessionCookie(consumed.Cookies())

	// Back from the login the page asks again: opening it joins nothing.
	accepted := s.acceptAfterLogin(member, raw)
	s.Equal(fmt.Sprintf("/teams/%d/dashboard", s.team.ID), accepted.Headers().Get("Location"))

	dashboard, err := s.Http(s.T()).WithCookie(member).Get(fmt.Sprintf("/teams/%d/dashboard", s.team.ID))
	s.Nil(err)
	dashboard.AssertOk()

	var budi models.User
	s.Nil(facades.Orm().Query().Where("email", "budi@example.com").FirstOrFail(&budi))

	var membership models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).Where("user_id", budi.ID).FirstOrFail(&membership))
	flags := services.RolePermissions(membership.Role)
	s.Equal(services.RoleEditor, membership.Role)
	s.False(flags.Can("manage_members"))
	s.False(flags.Can("manage_settings"))

	var invitation models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).FirstOrFail(&invitation))
	s.NotNil(invitation.AcceptedAt)
}

// An invitee without an account signs up from the landing page and is
// sent back to the invitation.
func (s *InvitationFlowTestSuite) TestInviteeSignsUpAndAccepts() {
	cookie := s.MemberLogin("ayu@example.com")

	raw := s.inviteViaHTTP(cookie, "baru@example.com", services.RoleAdmin)

	landing, err := s.Http(s.T()).Get("/invitations/" + raw)
	s.Nil(err)
	landing.AssertOk()
	s.Contains(s.Content(landing), "Log in to accept")
	s.Contains(s.Content(landing), `href="/register"`)
	guest := s.SessionCookie(landing.Cookies())

	magic, err := s.auth.RequestSignupLink("baru@example.com", "Baru")
	s.Nil(err)

	consumed, err := s.Http(s.T()).WithCookie(guest).Post("/login/magic/"+magic, nil)
	s.Nil(err)
	consumed.AssertFound()
	s.Equal("/invitations/"+raw, consumed.Headers().Get("Location"))
	member := s.SessionCookie(consumed.Cookies())

	accepted := s.acceptAfterLogin(member, raw)
	s.Equal(fmt.Sprintf("/teams/%d/dashboard", s.team.ID), accepted.Headers().Get("Location"))

	var baru models.User
	s.Nil(facades.Orm().Query().Where("email", "baru@example.com").FirstOrFail(&baru))
	s.Equal("Baru", baru.Name)

	var membership models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).Where("user_id", baru.ID).FirstOrFail(&membership))
	s.Equal(services.RoleAdmin, membership.Role)
	// Auto-registration through an invitation creates no team of their own (D3).
	total, err := facades.Orm().Query().Model(&models.Team{}).Where("owner_id", baru.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)
}

func (s *InvitationFlowTestSuite) TestMismatchLandingAndForcedAcceptRejected() {
	cookie := s.MemberLogin("ayu@example.com")

	raw := s.inviteViaHTTP(cookie, "budi@example.com", services.RoleEditor)

	s.Nil(facades.Orm().Query().Create(&models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Citra", Email: "citra@example.com", Locale: "en"}))
	citra := s.MemberLogin("citra@example.com")

	landing, err := s.Http(s.T()).WithCookie(citra).Get("/invitations/" + raw)
	s.Nil(err)
	landing.AssertOk()
	s.Contains(s.Content(landing), `data-alert="danger"`)
	s.Contains(s.Content(landing), "citra@example.com")

	forced, err := s.Http(s.T()).WithCookie(citra).Post("/invitations/"+raw+"/accept", nil)
	s.Nil(err)
	forced.AssertFound()
	s.Equal("/invitations/"+raw, forced.Headers().Get("Location"))

	var citraUser models.User
	s.Nil(facades.Orm().Query().Where("email", "citra@example.com").FirstOrFail(&citraUser))

	total, err := facades.Orm().Query().Model(&models.TeamUser{}).
		Where("team_id", s.team.ID).Where("user_id", citraUser.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)

	var invitation models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).FirstOrFail(&invitation))
	s.Nil(invitation.AcceptedAt)
}

// D3: declining hands the logged-in invitee a head account of their own.
func (s *InvitationFlowTestSuite) TestDeclineHandsInviteeTheirOwnTeam() {
	s.Nil(facades.Orm().Query().Create(&models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Budi", Email: "budi@example.com", Locale: "en"}))
	cookie := s.MemberLogin("ayu@example.com")

	raw := s.inviteViaHTTP(cookie, "budi@example.com", services.RoleEditor)

	budi := s.MemberLogin("budi@example.com")
	declined, err := s.Http(s.T()).WithCookie(budi).Post("/invitations/"+raw+"/decline", nil)
	s.Nil(err)
	declined.AssertFound()
	s.Equal("/dashboard", declined.Headers().Get("Location"))

	var budiUser models.User
	s.Nil(facades.Orm().Query().Where("email", "budi@example.com").FirstOrFail(&budiUser))
	s.True(services.HasTeam(&budiUser))
}

// D3: a guest can decline too — the raw link is the credential (I5).
func (s *InvitationFlowTestSuite) TestGuestDeclineCancelsInvite() {
	cookie := s.MemberLogin("ayu@example.com")

	raw := s.inviteViaHTTP(cookie, "budi@example.com", services.RoleEditor)

	declined, err := s.Http(s.T()).Post("/invitations/"+raw+"/decline", nil)
	s.Nil(err)
	declined.AssertFound()
	s.Equal("/login", declined.Headers().Get("Location"))

	s.False(services.NewInvitationService().HasPendingForEmail("budi@example.com"))
}

func (s *InvitationFlowTestSuite) TestResendRotatesAndRevokeRemoves() {
	s.Nil(facades.Orm().Query().Create(&models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Budi", Email: "budi@example.com", Locale: "en"}))
	cookie := s.MemberLogin("ayu@example.com")

	raw := s.inviteViaHTTP(cookie, "budi@example.com", services.RoleEditor)

	var invitation models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).FirstOrFail(&invitation))

	resent, err := s.Http(s.T()).WithCookie(cookie).
		Post(fmt.Sprintf("/teams/%d/invitations/%d/resend", s.team.ID, invitation.ID), nil)
	s.Nil(err)
	resent.AssertFound()
	s.Equal(fmt.Sprintf("/teams/%d/settings/members", s.team.ID), resent.Headers().Get("Location"))

	follow, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/settings/members", s.team.ID))
	s.Nil(err)
	s.Contains(s.Content(follow), flashed("invitation.resent"))

	// The rotated token kills the first link (I5).
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).FirstOrFail(&invitation))
	s.NotEqual(support.HashToken(raw), invitation.TokenHash)

	budi := s.MemberLogin("budi@example.com")
	dead, err := s.Http(s.T()).WithCookie(budi).Post("/invitations/"+raw+"/accept", nil)
	s.Nil(err)
	dead.AssertFound()
	s.Equal("/", dead.Headers().Get("Location"))

	gone, err := s.Http(s.T()).WithCookie(budi).Get("/invitations/" + raw)
	s.Nil(err)
	gone.AssertFound()
	s.Equal("/", gone.Headers().Get("Location"))

	var budiUser models.User
	s.Nil(facades.Orm().Query().Where("email", "budi@example.com").FirstOrFail(&budiUser))

	total, err := facades.Orm().Query().Model(&models.TeamUser{}).
		Where("team_id", s.team.ID).Where("user_id", budiUser.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)

	revoked, err := s.Http(s.T()).WithCookie(cookie).
		Delete(fmt.Sprintf("/teams/%d/invitations/%d", s.team.ID, invitation.ID), nil)
	s.Nil(err)
	revoked.AssertFound()

	follow, err = s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/settings/members", s.team.ID))
	s.Nil(err)
	s.Contains(s.Content(follow), flashed("invitation.revoked"))

	total, err = facades.Orm().Query().Model(&models.TeamInvitation{}).
		Where("team_id", s.team.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)
}

func (s *InvitationFlowTestSuite) TestInviteRequiresManageMembers() {
	s.Nil(facades.Orm().Query().Create(&models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Budi", Email: "budi@example.com", Locale: "en"}))
	var budi models.User
	s.Nil(facades.Orm().Query().Where("email", "budi@example.com").FirstOrFail(&budi))
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: s.team.ID,
		UserID: budi.ID,
		Role:   services.RoleEditor,
	}))

	cookie := s.MemberLogin("budi@example.com")

	form := url.Values{"email": {"citra@example.com"}, "role": {"editor"}}.Encode()
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(fmt.Sprintf("/teams/%d/invitations", s.team.ID), strings.NewReader(form))
	s.Nil(err)
	res.AssertFound()

	follow, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/settings/members", s.team.ID))
	s.Nil(err)
	s.Contains(s.Content(follow), flashed("team.forbidden"))

	total, err := facades.Orm().Query().Model(&models.TeamInvitation{}).
		Where("team_id", s.team.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)
}

// D3: duplicates are refused, but a member of another team can be invited
// and join; joining makes that team current, and the landing page then
// points to its dashboard.
func (s *InvitationFlowTestSuite) TestDuplicatesRefusedButMembersOfOtherTeamsJoin() {
	busy := s.User("Budi", "budi@example.com")
	own, err := s.teams.CreateTeam(busy, "Budi's own")
	s.Nil(err)
	cookie := s.MemberLogin("ayu@example.com")

	raw := s.inviteViaHTTP(cookie, "budi@example.com", services.RoleEditor)
	_, err = s.invitations.Invite(s.owner, s.team, "BUDI@example.com", services.RoleEditor)
	s.Equal(services.ErrInvitationPending, err)

	member := s.MemberLogin("budi@example.com")
	res := s.acceptAfterLogin(member, raw)
	s.Equal(fmt.Sprintf("/teams/%d/dashboard", s.team.ID), res.Headers().Get("Location"))

	var stored models.User
	s.Nil(facades.Orm().Query().Where("id", busy.ID).First(&stored))
	s.Equal(s.team.ID, stored.CurrentTeamID)
	s.Len(services.TeamsOf(&stored), 2)
	s.Equal(services.RoleOwner, services.RoleFor(own, &stored))
	s.Equal(fmt.Sprintf("/teams/%d/dashboard", s.team.ID), s.Get(member, "/dashboard").Headers().Get("Location"))

	_, err = s.invitations.Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
	s.Equal(services.ErrInvitationAlreadyMember, err)

	// A second link to the same team (sent before the first was accepted).
	second := strings.Repeat("ab", 32)
	s.Nil(facades.Orm().Query().Create(&models.TeamInvitation{
		TeamID: s.team.ID, Email: "budi@example.com", Role: services.RoleViewer, TokenHash: support.HashToken(second),
		InvitedBy: s.owner.ID, ExpiresAt: carbon.NewDateTime(carbon.Now().AddDay()),
	}))
	landing := s.Content(s.Get(member, "/invitations/"+second))
	s.Contains(landing, "You already belong to this team.")
	s.Contains(landing, fmt.Sprintf(`href="/teams/%d/dashboard"`, s.team.ID))
	s.NotContains(landing, `/accept"`)
}

// Starting a team of one's own keeps pending invitations to other teams.
func (s *InvitationFlowTestSuite) TestStartingATeamKeepsPendingInvitations() {
	raw, err := s.invitations.Invite(s.owner, s.team, "later@example.com", services.RoleEditor)
	s.Nil(err)
	invitee := s.User("Later", "later@example.com")

	_, err = s.teams.CreateTeam(invitee, "Mine")
	s.Nil(err)
	s.True(s.invitations.HasPendingForEmail("later@example.com"))

	_, err = s.invitations.Accept(invitee, raw)
	s.Nil(err)
	s.Len(services.TeamsOf(invitee), 2)
}

// inviteViaHTTP posts an invite and returns the one-time copied link (M3-2/M3-3).
func (s *InvitationFlowTestSuite) inviteViaHTTP(cookie *http.Cookie, email string, role string) string {
	form := url.Values{
		"email": {email},
		"role":  {role},
	}.Encode()

	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(fmt.Sprintf("/teams/%d/invitations", s.team.ID), strings.NewReader(form))
	s.Nil(err)
	res.AssertFound()
	s.Equal(fmt.Sprintf("/teams/%d/settings/members", s.team.ID), res.Headers().Get("Location"))

	membersPage, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/settings/members", s.team.ID))
	s.Nil(err)
	membersPage.AssertOk()
	s.Contains(s.Content(membersPage), flashed("invitation.sent"))

	matches := regexp.MustCompile(`invitations\\?/([0-9a-f]{64})`).FindStringSubmatch(s.Content(membersPage))
	s.NotNil(matches, "one-time invite link missing from members page")

	return matches[1]
}

// acceptAfterLogin opens the invitation as the freshly signed-in invitee
// (no membership yet: GET never accepts), then presses Accept.
func (s *InvitationFlowTestSuite) acceptAfterLogin(member *http.Cookie, raw string) testinghttp.Response {
	page, err := s.Http(s.T()).WithCookie(member).Get("/invitations/" + raw)
	s.Nil(err)
	page.AssertOk()
	s.Contains(s.Content(page), `action="/invitations/`+raw+`/accept"`)
	var invitation models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("token_hash", support.HashToken(raw)).FirstOrFail(&invitation))
	s.Nil(invitation.AcceptedAt, "opening the link accepted nothing")

	res := s.PostForm(member, "/invitations/"+raw+"/accept", "")
	res.AssertFound()

	return res
}

// The in-app notification links an invitation by id (no raw token stored):
// it opens and accepts only for the signed-in invitee.
func (s *InvitationFlowTestSuite) TestNotificationLinkWorksOnlyForInvitee() {
	budi := s.User("Budi", "budi@example.com")
	s.User("Cici", "cici@example.com")
	cookie := s.MemberLogin("ayu@example.com")
	raw := s.inviteViaHTTP(cookie, "budi@example.com", services.RoleEditor)

	var notification models.Notification
	s.Nil(facades.Orm().Query().Where("user_id", budi.ID).Where("type", "invite.received").FirstOrFail(&notification))
	s.NotContains(string(notification.Data), raw, "raw token never stored")
	var invitation models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).FirstOrFail(&invitation))
	link := services.ReceivedInvitationURL(invitation.ID)
	s.Contains(string(notification.Data), link)

	// Someone else cannot open or use it.
	other := s.MemberLogin("cici@example.com")
	s.Get(other, link).AssertNotFound()
	s.PostForm(other, link+"/accept", "").AssertFound()
	s.Nil(facades.Orm().Query().Where("id", invitation.ID).FirstOrFail(&invitation))
	s.Nil(invitation.AcceptedAt)

	member := s.MemberLogin("budi@example.com")
	page := s.Get(member, link)
	page.AssertOk()
	s.Contains(s.Content(page), `action="`+link+`/accept"`)

	res := s.PostForm(member, link+"/accept", "")
	res.AssertFound()
	s.Equal(fmt.Sprintf("/teams/%d/dashboard", s.team.ID), res.Headers().Get("Location"))
}

// A team sends at most limits.team_invites_per_day invitation mails in 24
// hours; a resend takes one too.
func (s *InvitationFlowTestSuite) TestTeamSendsLimitedInvitationMailsADay() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"limits.team_invites_per_day": "2"}))
	_, err := s.invitations.Invite(s.owner, s.team, "a@example.com", services.RoleEditor)
	s.Nil(err)
	_, err = s.invitations.Invite(s.owner, s.team, "b@example.com", services.RoleEditor)
	s.Nil(err)

	_, err = s.invitations.Invite(s.owner, s.team, "c@example.com", services.RoleEditor)
	s.Equal(services.ErrInvitationDailyLimit, err)
	var pending models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("email", "a@example.com").First(&pending))
	_, err = s.invitations.Resend(s.owner, s.team, &pending)
	s.Equal(services.ErrInvitationDailyLimit, err)
}

// A member joins at most limits.teams_joined_per_user teams by invitation;
// teams they own do not count, and a refused invitation stays open.
func (s *InvitationFlowTestSuite) TestMemberJoinsLimitedNumberOfTeams() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"limits.teams_joined_per_user": "1"}))
	secondOwner := s.User("Dewi", "dewi@example.com")
	second, err := s.teams.CreateTeam(secondOwner, "Globex")
	s.Nil(err)
	member := s.User("Budi", "budi@example.com")
	_, err = s.teams.CreateTeam(member, "Budi's team")
	s.Nil(err)

	raw, err := s.invitations.Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
	s.Nil(err)
	_, err = s.invitations.Accept(member, raw)
	s.Nil(err, "teams they own do not count")

	raw, err = s.invitations.Invite(secondOwner, second, "budi@example.com", services.RoleEditor)
	s.Nil(err)
	landing := s.Get(s.MemberLogin("budi@example.com"), "/invitations/"+raw)
	landing.AssertOk()
	page := s.Content(landing)
	s.Contains(page, "data-join-limit")
	s.NotContains(page, `/accept"`)

	_, err = s.invitations.Accept(member, raw)
	s.Equal(services.ErrInvitationJoinLimit, err)
	s.False(services.IsMember(second, member))
	var invitation models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("token_hash", support.HashToken(raw)).First(&invitation))
	s.Nil(invitation.AcceptedAt)
}

// A resend that races the invitee's accept finds the invitation used: no
// new token, so no mail goes out.
func (s *InvitationFlowTestSuite) TestResendOfAcceptedInvitationSendsNoMail() {
	mails := s.QueueMails()
	member := s.User("Budi", "budi@example.com")
	raw, err := s.invitations.Invite(s.owner, s.team, "budi@example.com", services.RoleEditor)
	s.Require().Nil(err)
	var stale models.TeamInvitation
	s.Require().Nil(facades.Orm().Query().Where("team_id", s.team.ID).FirstOrFail(&stale))

	_, err = s.invitations.Accept(member, raw)
	s.Require().Nil(err)
	sent := len(mails())

	_, err = s.invitations.Resend(s.owner, s.team, &stale)
	s.ErrorIs(err, services.ErrInvitationUsed)
	s.Len(mails(), sent)
	var row models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("id", stale.ID).FirstOrFail(&row))
	s.Equal(support.HashToken(raw), row.TokenHash)
}

// An expired invitation can be removed, and is not revived next to a newer
// one or for someone who joined meanwhile.
func (s *InvitationFlowTestSuite) TestExpiredInvitationIsRemovedNotDuplicated() {
	cookie := s.MemberLogin("ayu@example.com")
	service := services.NewInvitationService()
	var ayu models.User
	s.Nil(facades.Orm().Query().Where("email", "ayu@example.com").FirstOrFail(&ayu))

	s.inviteViaHTTP(cookie, "budi@example.com", services.RoleEditor)
	var old models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).FirstOrFail(&old))
	_, err := facades.Orm().Query().Model(&models.TeamInvitation{}).Where("id", old.ID).
		Update("expires_at", carbon.NewDateTime(carbon.Now().SubDay()))
	s.Nil(err)
	s.inviteViaHTTP(cookie, "budi@example.com", services.RoleEditor)

	path := fmt.Sprintf("/teams/%d/invitations/%d", s.team.ID, old.ID)
	res, err := s.Http(s.T()).WithCookie(cookie).Post(path+"/resend", nil)
	s.Nil(err)
	res.AssertFound()
	var after models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("id", old.ID).FirstOrFail(&after))
	s.Equal(old.TokenHash, after.TokenHash, "not revived")

	s.Nil(service.Revoke(&ayu, s.team, &after))
	s.ErrorIs(service.Revoke(&ayu, s.team, &after), services.ErrInvitationNotFound)
}
