package feature

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/tests"
)

// CSRF is off for the other suites (APP_ENV=testing); this one turns it on.
type CsrfTestSuite struct {
	suite.Suite
	tests.TestCase
}

func TestCsrfTestSuite(t *testing.T) {
	suite.Run(t, new(CsrfTestSuite))
}

func (s *CsrfTestSuite) SetupTest() {
	s.TruncateAllTables()
	facades.Config().Add("http.csrf", true)
}

func (s *CsrfTestSuite) TearDownTest() {
	facades.Config().Add("http.csrf", false)
}

func (s *CsrfTestSuite) TestStateChangingRequestsNeedTheToken() {
	page, err := s.Http(s.T()).Get("/login")
	s.Nil(err)
	page.AssertOk()

	var session, xsrf *http.Cookie
	for _, cookie := range page.Cookies() {
		switch cookie.Name {
		case facades.Config().GetString("session.cookie"):
			session = cookie
		case "XSRF-TOKEN":
			xsrf = cookie
		}
	}
	s.Require().NotNil(session)
	s.Require().NotNil(xsrf)
	token, err := url.QueryUnescape(xsrf.Value)
	s.Nil(err)
	s.NotEmpty(token)

	post := func(headers map[string]string, body string) testinghttp.Response {
		req := s.Http(s.T()).WithCookie(session).WithHeader("Content-Type", "application/x-www-form-urlencoded")
		for key, value := range headers {
			req = req.WithHeader(key, value)
		}
		res, err := req.Post("/login/magic-link", strings.NewReader(body))
		s.Nil(err)

		return res
	}

	// Missing or wrong token → 419.
	post(nil, "email=a@example.com").AssertStatus(419)
	post(map[string]string{"X-CSRF-TOKEN": "nope"}, "email=a@example.com").AssertStatus(419)

	// htmx header, Inertia's cookie echo and the plain form field all pass.
	post(map[string]string{"X-CSRF-TOKEN": token}, "email=b@example.com").AssertFound()
	post(map[string]string{"X-XSRF-TOKEN": xsrf.Value}, "email=c@example.com").AssertFound()
	post(nil, url.Values{"email": {"d@example.com"}, "_token": {token}}.Encode()).AssertFound()
}

// The Bearer API has no session, so CSRF never applies to it.
func (s *CsrfTestSuite) TestApiIsNotChecked() {
	res, err := s.Http(s.T()).WithHeader("Content-Type", "application/json").
		Post("/api/v1/teams/1/projects", strings.NewReader(`{"name":"x"}`))
	s.Nil(err)
	res.AssertStatus(http.StatusUnauthorized)
}
