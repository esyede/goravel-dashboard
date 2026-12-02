package feature

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type DashboardWidgetsTestSuite struct {
	tests.FeatureSuite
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
	s.Admin("Root", "admin@saas.test")

	s.User("Budi", "budi@example.com")
	s.User("Citra", "citra@example.com")

	raw, err := services.NewAdminAuthService().RequestMagicLink("admin@saas.test")
	s.Nil(err)
	login, err := s.Http(s.T()).Post("/admin/login/magic/"+raw, nil)
	s.Nil(err)
	cookie := s.session(login)

	// Login creates the row the activity widget shows.
	body := s.Content(s.Get(cookie, "/admin/dashboard"))
	s.Contains(body, `href="/admin/users/`)
	s.Contains(body, "budi@example.com")
	s.Contains(body, "citra@example.com")
	s.Contains(body, `data-action="admin.login"`)
}

// TestTeamFeedShowsOnlyCurrentTeamRows covers M8-4 team activity feed.
func (s *DashboardWidgetsTestSuite) TestTeamFeedShowsOnlyCurrentTeamRows() {
	owner := s.User("Ayu", "ayu@example.com")
	first, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	second, err := s.teams.CreateTeam(s.User("Budi", "budi@example.com"), "Side")
	s.Nil(err)

	// One row per team; the feed must only surface its own team's row.
	s.log("team.create", first.ID)
	s.log("team.create", second.ID)

	cookie := s.MemberLogin(owner.Email)
	body := s.Content(s.Get(cookie, fmt.Sprintf("/teams/%d/dashboard", first.ID)))

	// 2 team.create rows exist; only 1 lands in this team's feed.
	s.Equal(1, strings.Count(body, `data-action="team.create"`))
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
