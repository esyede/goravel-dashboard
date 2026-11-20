package feature

import (
	"fmt"
	"net/http"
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

type DashboardWidgetsTestSuite struct {
	suite.Suite
	tests.TestCase
	auth  *services.AuthService
	teams *services.TeamService
}

func TestDashboardWidgetsTestSuite(t *testing.T) {
	suite.Run(t, new(DashboardWidgetsTestSuite))
}

func (s *DashboardWidgetsTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.teams = services.NewTeamService()
}

// TestAdminDashboardShowsRecentSignupsAndActivity covers M8-4 admin widgets.
func (s *DashboardWidgetsTestSuite) TestAdminDashboardShowsRecentSignupsAndActivity() {
	s.admin("Root", "admin@saas.test")

	s.user("Budi", "budi@example.com")
	s.user("Citra", "citra@example.com")

	raw, err := services.NewAdminAuthService().RequestMagicLink("admin@saas.test")
	s.Nil(err)
	login, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	cookie := s.session(login)

	// Login creates the row the activity widget shows.
	body := s.content(s.get(cookie, "/admin/dashboard"))
	s.Contains(body, `"recentSignups":`)
	s.Contains(body, `"email":"budi@example.com"`)
	s.Contains(body, `"email":"citra@example.com"`)
	s.Contains(body, `"recentActivity":`)
	s.Contains(body, `"action":"admin.login"`)
}

// TestTeamFeedShowsOnlyCurrentTeamRows covers M8-4 team activity feed.
func (s *DashboardWidgetsTestSuite) TestTeamFeedShowsOnlyCurrentTeamRows() {
	owner := s.user("Ayu", "ayu@example.com")
	first, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	second, err := s.teams.CreateTeam(s.user("Budi", "budi@example.com"), "Side")
	s.Nil(err)

	// One row per team; the feed must only surface its own team's row.
	s.log("team.create", first.ID)
	s.log("team.create", second.ID)

	cookie := s.login(owner.Email)
	body := s.content(s.get(cookie, fmt.Sprintf("/teams/%d/dashboard", first.ID)))

	// 2 team.create rows exist; only 1 lands in this team's feed (props JSON).
	s.Equal(1, strings.Count(body, `"action":"team.create"`))
}

func (s *DashboardWidgetsTestSuite) log(action string, teamID uint) {
	id := teamID
	s.Nil(facades.Orm().Query().Create(&models.ActivityLog{
		ActorType: "user", ActorID: &id,
		Action: action, SubjectType: "team", SubjectID: &id, TeamID: &id,
	}))
}

func (s *DashboardWidgetsTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *DashboardWidgetsTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *DashboardWidgetsTestSuite) admin(name, email string) *models.Admin {
	admin := &models.Admin{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

func (s *DashboardWidgetsTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.session(res)
}

func (s *DashboardWidgetsTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *DashboardWidgetsTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
