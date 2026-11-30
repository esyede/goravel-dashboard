package feature

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AuthFlowTestSuite struct {
	suite.Suite
	tests.TestCase
	auth *services.AuthService
}

func TestAuthFlowTestSuite(t *testing.T) {
	suite.Run(t, new(AuthFlowTestSuite))
}

func (s *AuthFlowTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
}

func (s *AuthFlowTestSuite) TestLoginPageRenders() {
	res, err := s.Http(s.T()).Get("/login")
	s.Nil(err)
	res.AssertOk()
}

func (s *AuthFlowTestSuite) TestMagicLinkValidationErrors() {
	res, err := s.Http(s.T()).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/login/magic-link", strings.NewReader("email=not-an-email"))
	s.Nil(err)
	res.AssertFound()

	follow, err := s.Http(s.T()).WithCookie(s.sessionCookie(res.Cookies())).Get("/login")
	s.Nil(err)
	follow.AssertSee([]string{`id="email-error"`}, false)
}

func (s *AuthFlowTestSuite) TestMagicLinkFlow() {
	form := url.Values{"email": {"Ayu@Example.com"}}.Encode()
	res, err := s.Http(s.T()).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/login/magic-link", strings.NewReader(form))
	s.Nil(err)
	res.AssertFound()

	follow, err := s.Http(s.T()).WithCookie(s.sessionCookie(res.Cookies())).Get("/login")
	s.Nil(err)
	follow.AssertSee([]string{`data-login-sent`}, false)

	raw, err := s.auth.RequestMagicLink("ayu@example.com")
	s.Nil(err)

	res, err = s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	loggedIn, err := s.Http(s.T()).WithCookie(s.sessionCookie(res.Cookies())).Get("/login")
	s.Nil(err)
	loggedIn.AssertFound()

	var user models.User
	s.Nil(facades.Orm().Query().Where("email", "ayu@example.com").FirstOrFail(&user))
	s.NotNil(user.EmailVerifiedAt)
}

func (s *AuthFlowTestSuite) TestBadLinkFlashesError() {
	res, err := s.Http(s.T()).Get("/login/magic/deadbeef")
	s.Nil(err)
	res.AssertFound()

	follow, err := s.Http(s.T()).WithCookie(s.sessionCookie(res.Cookies())).Get("/login")
	s.Nil(err)
	body, err := follow.Content()
	s.Nil(err)
	s.Contains(body, alerted("danger", "auth.invalid_link"))
}

func (s *AuthFlowTestSuite) TestDashboardRequiresLogin() {
	res, err := s.Http(s.T()).Get("/dashboard")
	s.Nil(err)
	res.AssertFound()
}

func (s *AuthFlowTestSuite) TestLoginAndLogout() {
	s.Nil(facades.Orm().Query().Create(&models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Budi", Email: "budi@example.com", Locale: "en"}))

	var budi models.User
	s.Nil(facades.Orm().Query().Where("email", "budi@example.com").FirstOrFail(&budi))
	s.Nil(createTeam(&budi))

	raw, err := s.auth.RequestMagicLink("budi@example.com")
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()
	cookie := s.sessionCookie(res.Cookies())

	dashboard, err := s.Http(s.T()).WithCookie(cookie).Get("/dashboard")
	s.Nil(err)
	dashboard.AssertFound()
	s.Contains(dashboard.Headers().Get("Location"), "/teams/")
	s.Contains(dashboard.Headers().Get("Location"), "/dashboard")

	out, err := s.Http(s.T()).WithCookie(cookie).Post("/logout", nil)
	s.Nil(err)
	out.AssertFound()
	cookie = s.sessionCookie(out.Cookies())

	guest, err := s.Http(s.T()).WithCookie(cookie).Get("/dashboard")
	s.Nil(err)
	guest.AssertFound()
}

func (s *AuthFlowTestSuite) TestOnboardingFlow() {
	raw, err := s.auth.RequestMagicLink("baru@example.com")
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()
	cookie := s.sessionCookie(res.Cookies())

	blocked, err := s.Http(s.T()).WithCookie(cookie).Get("/dashboard")
	s.Nil(err)
	blocked.AssertFound()

	form := url.Values{"name": {"Ayu"}, "locale": {"id"}, "terms": {"1"}}.Encode()
	done, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/onboarding", strings.NewReader(form))
	s.Nil(err)
	done.AssertFound()

	ok, err := s.Http(s.T()).WithCookie(cookie).Get("/dashboard")
	s.Nil(err)
	ok.AssertFound()
	s.Contains(ok.Headers().Get("Location"), "/teams/")

	team, err := s.Http(s.T()).WithCookie(cookie).Get(ok.Headers().Get("Location"))
	s.Nil(err)
	team.AssertOk()

	var user models.User
	s.Nil(facades.Orm().Query().Where("email", "baru@example.com").FirstOrFail(&user))
	s.Equal("Ayu", user.Name)
	s.Equal("id", user.Locale)
}

func (s *AuthFlowTestSuite) sessionCookie(cookies []*http.Cookie) *http.Cookie {
	name := facades.Config().GetString("session.cookie")
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}
