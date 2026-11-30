package feature

import (
	"net/http"
	"net/url"
	"regexp"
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

	var session *http.Cookie
	for _, cookie := range page.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			session = cookie
		}
	}
	s.Require().NotNil(session)
	body, err := page.Content()
	s.Nil(err)
	match := regexp.MustCompile(`<meta name="csrf-token" content="([^"]+)"`).FindStringSubmatch(body)
	s.Require().NotNil(match)
	token := match[1]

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

	// The htmx header and the plain form field both pass.
	post(map[string]string{"X-CSRF-TOKEN": token}, "email=b@example.com").AssertFound()
	post(nil, url.Values{"email": {"d@example.com"}, "_token": {token}}.Encode()).AssertFound()

	// Plain forms carry the token as a hidden field.
	s.Contains(body, `name="_token" value="`+token+`"`)
}

// The Bearer API has no session, so CSRF never applies to it: a write
// without a token reaches routing (404, the API has no write route yet)
// instead of failing the CSRF check (419).
func (s *CsrfTestSuite) TestApiIsNotChecked() {
	res, err := s.Http(s.T()).WithHeader("Content-Type", "application/json").
		Post("/api/v1/teams/1/members", strings.NewReader(`{"name":"x"}`))
	s.Nil(err)
	res.AssertStatus(http.StatusNotFound)
}
