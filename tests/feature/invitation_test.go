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
	suite.Suite
	tests.TestCase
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
	cookie := s.login("ayu@example.com")

	raw := s.inviteViaHTTP(cookie, "budi@example.com", services.RoleEditor)

	// Guest landing: team + invited email (M3-2).
	landing, err := s.Http(s.T()).Get("/invitations/" + raw)
	s.Nil(err)
	landing.AssertOk()
	s.Contains(s.content(landing), `"invitations/show"`)
	s.Contains(s.content(landing), `"email":"budi@example.com"`)
	s.Contains(s.content(landing), `"teamName":"Acme"`)
	guest := s.sessionCookie(landing.Cookies())

	// Login returns to the invitation route (route intent preserved).
	magic, err := s.auth.RequestMagicLink("budi@example.com")
	s.Nil(err)

	consumed, err := s.Http(s.T()).WithCookie(guest).Get("/login/magic/" + magic)
	s.Nil(err)
	consumed.AssertFound()
	s.Equal("/invitations/"+raw, consumed.Headers().Get("Location"))
	member := s.sessionCookie(consumed.Cookies())

	// Right after login the invitation is accepted automatically.
	accepted, err := s.Http(s.T()).WithCookie(member).Get("/invitations/" + raw)
	s.Nil(err)
	accepted.AssertFound()
	s.Equal(fmt.Sprintf("/teams/%d/dashboard", s.team.ID), accepted.Headers().Get("Location"))

	dashboard, err := s.Http(s.T()).WithCookie(member).Get(fmt.Sprintf("/teams/%d/dashboard", s.team.ID))
	s.Nil(err)
	dashboard.AssertOk()

	var budi models.User
	s.Nil(facades.Orm().Query().Where("email", "budi@example.com").FirstOrFail(&budi))

	var membership models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).Where("user_id", budi.ID).FirstOrFail(&membership))
	flags := services.RolePermissions(membership.Role)
	s.True(flags.Can("manage_projects"))
	s.False(flags.Can("manage_members"))
	s.False(flags.Can("manage_settings"))

	var invitation models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).FirstOrFail(&invitation))
	s.NotNil(invitation.AcceptedAt)
}

func (s *InvitationFlowTestSuite) TestUnknownEmailAutoRegistersAndAccepts() {
	cookie := s.login("ayu@example.com")

	raw := s.inviteViaHTTP(cookie, "baru@example.com", services.RoleAdmin)

	landing, err := s.Http(s.T()).Get("/invitations/" + raw)
	s.Nil(err)
	landing.AssertOk()
	guest := s.sessionCookie(landing.Cookies())

	magic, err := s.auth.RequestMagicLink("baru@example.com")
	s.Nil(err)

	consumed, err := s.Http(s.T()).WithCookie(guest).Get("/login/magic/" + magic)
	s.Nil(err)
	consumed.AssertFound()
	s.Equal("/invitations/"+raw, consumed.Headers().Get("Location"))
	member := s.sessionCookie(consumed.Cookies())

	accepted, err := s.Http(s.T()).WithCookie(member).Get("/invitations/" + raw)
	s.Nil(err)
	accepted.AssertFound()
	s.Equal(fmt.Sprintf("/teams/%d/dashboard", s.team.ID), accepted.Headers().Get("Location"))

	var baru models.User
	s.Nil(facades.Orm().Query().Where("email", "baru@example.com").FirstOrFail(&baru))

	var membership models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).Where("user_id", baru.ID).FirstOrFail(&membership))
	s.Equal(services.RoleAdmin, membership.Role)
	// Auto-registration through an invitation creates no team of their own (D3).
	total, err := facades.Orm().Query().Model(&models.Team{}).Where("owner_id", baru.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)
}

func (s *InvitationFlowTestSuite) TestMismatchLandingAndForcedAcceptRejected() {
	cookie := s.login("ayu@example.com")

	raw := s.inviteViaHTTP(cookie, "budi@example.com", services.RoleEditor)

	s.Nil(facades.Orm().Query().Create(&models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Citra", Email: "citra@example.com", Locale: "en"}))
	citra := s.login("citra@example.com")

	landing, err := s.Http(s.T()).WithCookie(citra).Get("/invitations/" + raw)
	s.Nil(err)
	landing.AssertOk()
	s.Contains(s.content(landing), `"mismatch":true`)
	s.Contains(s.content(landing), `"viewerEmail":"citra@example.com"`)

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
	cookie := s.login("ayu@example.com")

	raw := s.inviteViaHTTP(cookie, "budi@example.com", services.RoleEditor)

	budi := s.login("budi@example.com")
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
	cookie := s.login("ayu@example.com")

	raw := s.inviteViaHTTP(cookie, "budi@example.com", services.RoleEditor)

	declined, err := s.Http(s.T()).Post("/invitations/"+raw+"/decline", nil)
	s.Nil(err)
	declined.AssertFound()
	s.Equal("/login", declined.Headers().Get("Location"))

	s.False(services.NewInvitationService().HasPendingForEmail("budi@example.com"))
}

func (s *InvitationFlowTestSuite) TestResendRotatesAndRevokeRemoves() {
	s.Nil(facades.Orm().Query().Create(&models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Budi", Email: "budi@example.com", Locale: "en"}))
	cookie := s.login("ayu@example.com")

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
	s.Contains(s.content(follow), flashed("invitation.resent"))

	// The rotated token kills the first link (I5).
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).FirstOrFail(&invitation))
	s.NotEqual(support.HashToken(raw), invitation.TokenHash)

	budi := s.login("budi@example.com")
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
	s.Contains(s.content(follow), flashed("invitation.revoked"))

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

	cookie := s.login("budi@example.com")

	form := url.Values{"email": {"citra@example.com"}, "role": {"editor"}}.Encode()
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(fmt.Sprintf("/teams/%d/invitations", s.team.ID), strings.NewReader(form))
	s.Nil(err)
	res.AssertFound()

	follow, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/settings/members", s.team.ID))
	s.Nil(err)
	s.Contains(s.content(follow), flashed("team.forbidden"))

	total, err := facades.Orm().Query().Model(&models.TeamInvitation{}).
		Where("team_id", s.team.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)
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
	s.Contains(s.content(membersPage), flashed("invitation.sent"))

	matches := regexp.MustCompile(`invitations\\?/([0-9a-f]{64})`).FindStringSubmatch(s.content(membersPage))
	s.NotNil(matches, "one-time invite link missing from members page")

	return matches[1]
}

func (s *InvitationFlowTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.sessionCookie(res.Cookies())
}

func (s *InvitationFlowTestSuite) sessionCookie(cookies []*http.Cookie) *http.Cookie {
	name := facades.Config().GetString("session.cookie")
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *InvitationFlowTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
