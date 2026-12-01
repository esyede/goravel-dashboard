package feature

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/suite"

	"goravel/app/services"
	"goravel/tests"
)

type ErrorPageTestSuite struct {
	tests.FeatureSuite
	auth  *services.AuthService
	teams *services.TeamService
}

func TestErrorPageTestSuite(t *testing.T) {
	suite.Run(t, new(ErrorPageTestSuite))
}

func (s *ErrorPageTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.teams = services.NewTeamService()
}

func (s *ErrorPageTestSuite) TestForbiddenPage() {
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	s.User("Budi", "budi@example.com")
	cookie := s.MemberLogin("budi@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/dashboard", team.ID))
	s.Nil(err)
	res.AssertStatus(403)
	s.Contains(s.Content(res), `data-error="403"`)
}

func (s *ErrorPageTestSuite) TestNotFoundPage() {
	res, err := s.Http(s.T()).Get("/no-such-page")
	s.Nil(err)
	res.AssertStatus(404)
	s.Contains(s.Content(res), `data-error="404"`)
}

func (s *ErrorPageTestSuite) TestErrorPageShells() {
	// Guest gets the guest shell, member gets the app shell (M5-2).
	guest, err := s.Http(s.T()).Get("/no-such-page")
	s.Nil(err)
	s.Contains(s.Content(guest), `data-error="404"`)

	s.User("Ayu", "ayu@example.com")
	cookie := s.MemberLogin("ayu@example.com")

	member := s.Get(cookie, "/no-such-page")
	member.AssertStatus(404)
	s.Contains(s.Content(member), `data-error="404"`)
	// Member shell (sidebar) vs. the guest card.
	s.Contains(s.Content(member), `class="main-sidebar"`)
	s.NotContains(s.Content(guest), `class="main-sidebar"`)
	s.Contains(s.Content(guest), `class="login-box`)
}
