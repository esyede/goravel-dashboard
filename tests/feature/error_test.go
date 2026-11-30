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

type ErrorPageTestSuite struct {
	suite.Suite
	tests.TestCase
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
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	s.user("Budi", "budi@example.com")
	cookie := s.login("budi@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/dashboard", team.ID))
	s.Nil(err)
	res.AssertStatus(403)
	s.Contains(s.content(res), `data-error="403"`)
}

func (s *ErrorPageTestSuite) TestNotFoundPage() {
	res, err := s.Http(s.T()).Get("/no-such-page")
	s.Nil(err)
	res.AssertStatus(404)
	s.Contains(s.content(res), `data-error="404"`)
}

func (s *ErrorPageTestSuite) TestErrorPageShells() {
	// Guest gets the guest shell, member gets the app shell (M5-2).
	guest, err := s.Http(s.T()).Get("/no-such-page")
	s.Nil(err)
	s.Contains(s.content(guest), `data-error="404"`)

	s.user("Ayu", "ayu@example.com")
	cookie := s.login("ayu@example.com")

	member := s.get(cookie, "/no-such-page")
	member.AssertStatus(404)
	s.Contains(s.content(member), `data-error="404"`)
	// Member shell (sidebar) vs. the guest card.
	s.Contains(s.content(member), `class="main-sidebar"`)
	s.NotContains(s.content(guest), `class="main-sidebar"`)
	s.Contains(s.content(guest), `class="login-box`)
}

func (s *ErrorPageTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *ErrorPageTestSuite) login(email string) *http.Cookie {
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

func (s *ErrorPageTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *ErrorPageTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
