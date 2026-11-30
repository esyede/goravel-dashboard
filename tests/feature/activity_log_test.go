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
	"goravel/tests"
)

type ActivityLogTestSuite struct {
	suite.Suite
	tests.TestCase
	auth  *services.AuthService
	teams *services.TeamService
}

func TestActivityLogTestSuite(t *testing.T) {
	suite.Run(t, new(ActivityLogTestSuite))
}

func (s *ActivityLogTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.teams = services.NewTeamService()
}

// TestMemberActionsPopulateLog clicks through the member app and checks
// actor/team/subject columns on every instrumented action (M8-1 acceptance).
func (s *ActivityLogTestSuite) TestMemberActionsPopulateLog() {
	owner := s.user("Ayu", "ayu@example.com")
	cookie := s.login("ayu@example.com")

	s.assertRow("auth.login", "user", owner.ID, nil)

	// Team lifecycle.
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/teams", strings.NewReader("name=Acme"))
	s.Nil(err)
	res.AssertFound()

	var team models.Team
	s.Nil(facades.Orm().Query().Where("name", "Acme").FirstOrFail(&team))
	s.assertRow("team.create", "user", owner.ID, &team.ID)

	form := url.Values{"name": {"Acme Inc"}}.Encode()
	_, err = s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d", team.ID), strings.NewReader(form))
	s.Nil(err)
	s.assertRow("team.rename", "user", owner.ID, &team.ID)

	// Project lifecycle.
	projectForm := url.Values{"name": {"Web"}, "description": {"site"}}.Encode()
	_, err = s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(fmt.Sprintf("/teams/%d/projects/create", team.ID), strings.NewReader(projectForm))
	s.Nil(err)

	var project models.Project
	s.Nil(facades.Orm().Query().Where("name", "Web").FirstOrFail(&project))
	s.assertRow("project.create", "user", owner.ID, &team.ID)

	edit := url.Values{"name": {"Web App"}, "description": {"site"}}.Encode()
	_, err = s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d/projects/%d", team.ID, project.ID), strings.NewReader(edit))
	s.Nil(err)
	s.assertRow("project.update", "user", owner.ID, &team.ID)

	_, err = s.Http(s.T()).WithCookie(cookie).
		Delete(fmt.Sprintf("/teams/%d/projects/%d", team.ID, project.ID), nil)
	s.Nil(err)
	s.assertRow("project.delete", "user", owner.ID, &team.ID)

	// Invitation lifecycle: create, accept (second user), revoke.
	invite := url.Values{"email": {"budi@example.com"}}.Encode()
	_, err = s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(fmt.Sprintf("/teams/%d/invitations", team.ID), strings.NewReader(invite))
	s.Nil(err)
	s.assertRow("invite.create", "user", owner.ID, &team.ID)

	// The one-time copy link carries the raw token (I5).
	follow := s.content(s.get(cookie, fmt.Sprintf("/teams/%d/settings/members", team.ID)))
	raw := rawToken(follow)

	s.user("Budi", "budi@example.com")
	budiCookie := s.login("budi@example.com")

	// Accept as Budi (actor becomes Budi).
	_, err = s.Http(s.T()).WithCookie(budiCookie).
		Post("/invitations/"+raw+"/accept", nil)
	s.Nil(err)
	accept := s.row("invite.accept")
	s.Equal("user", accept.ActorType)
	s.Require().NotNil(accept.ActorID)
	s.Equal(s.findByEmail("budi@example.com").ID, *accept.ActorID)
	s.Require().NotNil(accept.TeamID)
	s.Equal(team.ID, *accept.TeamID)

	// Permissions change + member remove (owner acts on Budi).
	budi := s.findByEmail("budi@example.com")
	flags := url.Values{"role": {"admin"}}.Encode()
	_, err = s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d/members/%d", team.ID, budi.ID), strings.NewReader(flags))
	s.Nil(err)
	s.assertRow("member.permissions_changed", "user", owner.ID, &team.ID)

	_, err = s.Http(s.T()).WithCookie(cookie).
		Delete(fmt.Sprintf("/teams/%d/members/%d", team.ID, budi.ID), nil)
	s.Nil(err)
	s.assertRow("member.remove", "user", owner.ID, &team.ID)

	// Revoke a fresh pending invitation.
	_, err = s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(fmt.Sprintf("/teams/%d/invitations", team.ID), strings.NewReader(url.Values{"email": {"citra@example.com"}}.Encode()))
	s.Nil(err)

	var pending models.TeamInvitation
	s.Nil(facades.Orm().Query().Where("email", "citra@example.com").FirstOrFail(&pending))
	_, err = s.Http(s.T()).WithCookie(cookie).
		Delete(fmt.Sprintf("/teams/%d/invitations/%d", team.ID, pending.ID), nil)
	s.Nil(err)
	s.assertRow("invite.revoke", "user", owner.ID, &team.ID)

	// Logout.
	_, err = s.Http(s.T()).WithCookie(cookie).Post("/logout", nil)
	s.Nil(err)
	s.assertRow("auth.logout", "user", owner.ID, nil)
}

func (s *ActivityLogTestSuite) TestTeamDeleteLogsBeforeRowIsGone() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Temp")
	s.Nil(err)
	cookie := s.login("ayu@example.com")

	_, err = s.Http(s.T()).WithCookie(cookie).Delete(fmt.Sprintf("/teams/%d", team.ID), nil)
	s.Nil(err)

	// The row survives the team deletion (append-only audit).
	row := s.row("team.delete")
	s.Require().NotNil(row.TeamID)
	s.Equal(team.ID, *row.TeamID)
}

func (s *ActivityLogTestSuite) TestOnboardingAndEmailChangeLogged() {
	owner := s.user("", "ayu@example.com")
	cookie := s.login("ayu@example.com")

	form := url.Values{"name": {"Ayu"}, "locale": {"id"}, "terms": {"1"}}.Encode()
	_, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/onboarding", strings.NewReader(form))
	s.Nil(err)
	s.assertRow("user.onboarding_completed", "user", owner.ID, nil)

	email := url.Values{"email": {"baru@example.com"}}.Encode()
	_, err = s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/settings/email", strings.NewReader(email))
	s.Nil(err)
	s.assertRow("user.email_change_requested", "user", owner.ID, nil)
}

func (s *ActivityLogTestSuite) TestAdminLoginLogged() {
	s.admin("Root", "admin@saas.test")
	raw, err := services.NewAdminAuthService().RequestMagicLink("admin@saas.test")
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	row := s.row("admin.login")
	s.Equal("admin", row.ActorType)
	s.Require().NotNil(row.ActorID)
	s.NotZero(*row.ActorID)
	s.Require().NotNil(row.SubjectID)
	s.Equal(*row.ActorID, *row.SubjectID)
}

func (s *ActivityLogTestSuite) TestMemberLeftLogsAsLeavingMember() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	s.user("Budi", "budi@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: team.ID, UserID: s.findByEmail("budi@example.com").ID, Role: services.RoleViewer,
	}))

	budiCookie := s.login("budi@example.com")
	_, err = s.Http(s.T()).WithCookie(budiCookie).
		Delete(fmt.Sprintf("/teams/%d/members/%d", team.ID, s.findByEmail("budi@example.com").ID), nil)
	s.Nil(err)

	row := s.row("member.left")
	s.Equal("user", row.ActorType)
	s.Require().NotNil(row.ActorID)
	s.Equal(s.findByEmail("budi@example.com").ID, *row.ActorID)
	s.Require().NotNil(row.TeamID)
	s.Equal(team.ID, *row.TeamID)
}

// assertRow checks the latest row for an action matches actor and team (M8-1).
func (s *ActivityLogTestSuite) assertRow(action, actorType string, actorID uint, teamID *uint) {
	row := s.row(action)
	s.Equal(actorType, row.ActorType)
	s.Require().NotNil(row.ActorID)
	s.Equal(actorID, *row.ActorID)
	if teamID != nil {
		s.Require().NotNil(row.TeamID)
		s.Equal(*teamID, *row.TeamID)
	}
}

func (s *ActivityLogTestSuite) row(action string) models.ActivityLog {
	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", action).OrderBy("id", "desc").FirstOrFail(&row))

	return row
}

func (s *ActivityLogTestSuite) findByEmail(email string) *models.User {
	var user models.User
	s.Nil(facades.Orm().Query().Where("email", email).FirstOrFail(&user))

	return &user
}

// rawToken pulls the raw join token out of the one-time flash invite link (I5).
func rawToken(body string) string {
	match := regexp.MustCompile(`data-invite-link[^>]*value="[^"]*/invitations/([^"]+)"|value="[^"]*/invitations/([^"]+)"[^>]*data-invite-link`).FindStringSubmatch(body)
	if match == nil {
		panic("flash inviteLink missing")
	}

	return match[1] + match[2]
}

func (s *ActivityLogTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *ActivityLogTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}

func (s *ActivityLogTestSuite) admin(name, email string) *models.Admin {
	admin := &models.Admin{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

func (s *ActivityLogTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *ActivityLogTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}
