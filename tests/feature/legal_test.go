package feature

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	frameworksupport "github.com/goravel/framework/support"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type LegalTestSuite struct {
	suite.Suite
	tests.TestCase
	auth *services.AuthService
}

func TestLegalTestSuite(t *testing.T) {
	suite.Run(t, new(LegalTestSuite))
}

func (s *LegalTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
}

// Acceptance M13-1: pages render EN/ID and footer links work logged-out.
func (s *LegalTestSuite) TestLegalPagesPublicAndLocalized() {
	terms := s.content(s.get(nil, "/terms"))
	s.get(nil, "/terms").AssertOk()
	s.Contains(terms, "Terms of Service")

	privacy := s.content(s.get(nil, "/privacy"))
	s.get(nil, "/privacy").AssertOk()
	s.Contains(privacy, "Privacy Policy")

	s.get(nil, "/login").AssertOk()

	// The footer links render client-side (CSR): they must ship in the built
	// client bundle (M13-1), while the routes they point to are probed above.
	matches, err := filepath.Glob(filepath.Join(frameworksupport.RelativePath, "public", "build", "assets", "*.js"))
	s.Nil(err)
	if len(matches) == 0 {
		s.T().Skip("public/build missing: run npm run build first")
	}
	var bundle strings.Builder
	for _, m := range matches {
		raw, err := os.ReadFile(m)
		s.Nil(err)
		bundle.Write(raw)
	}
	s.Contains(bundle.String(), `href="/terms"`)
	s.Contains(bundle.String(), `href="/privacy"`)

	// Switched locale serves the localized content (D5).
	res, err := s.Http(s.T()).Get("/locale/id")
	s.Nil(err)
	cookie := s.session(res)

	s.Contains(s.content(s.get(cookie, "/terms")), "Ketentuan Layanan")
	s.Contains(s.content(s.get(cookie, "/privacy")), "Kebijakan Privasi")
}

// Acceptance M13-1: a fresh account cannot skip consent.
func (s *LegalTestSuite) TestOnboardingRequiresConsent() {
	raw, err := s.auth.RequestMagicLink("baru@example.com")
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()
	cookie := s.session(res)

	// Without the checkbox the account stays unfinished.
	form := url.Values{"name": {"Ayu"}, "locale": {"id"}}.Encode()
	done := s.post(cookie, "/onboarding", form)
	done.AssertFound()
	s.Equal("/onboarding", done.Headers().Get("Location"))

	s.assertConsent("baru@example.com", false)

	blocked := s.get(cookie, "/dashboard")
	blocked.AssertFound()
	s.Equal("/onboarding", blocked.Headers().Get("Location"))

	// Legal pages stay reachable while gated (§4.3).
	s.get(cookie, "/terms").AssertOk()
	s.get(cookie, "/privacy").AssertOk()

	form = url.Values{"name": {"Ayu"}, "locale": {"id"}, "terms": {"1"}}.Encode()
	done = s.post(cookie, "/onboarding", form)
	done.AssertFound()
	s.Equal("/dashboard", done.Headers().Get("Location"))

	s.assertConsent("baru@example.com", true)
}

// M13-1: a named account without consent is still confined to onboarding.
func (s *LegalTestSuite) TestNamedUserWithoutConsentIsGated() {
	user := &models.User{Name: "Budi", Email: "budi@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	cookie := s.login("budi@example.com")

	for _, path := range []string{"/dashboard", "/settings/profile", "/notifications"} {
		res := s.get(cookie, path)
		res.AssertFound()
		s.Equal("/onboarding", res.Headers().Get("Location"))
	}

	s.get(cookie, "/terms").AssertOk()

	// Granting consent opens the app.
	form := url.Values{"name": {"Budi"}, "locale": {"en"}, "terms": {"1"}}.Encode()
	s.post(cookie, "/onboarding", form).AssertFound()

	res := s.get(cookie, "/settings/profile")
	res.AssertOk()
	s.assertConsent("budi@example.com", true)
}

func (s *LegalTestSuite) assertConsent(email string, accepted bool) {
	var user models.User
	s.Nil(facades.Orm().Query().Where("email", email).FirstOrFail(&user))

	if accepted {
		s.NotNil(user.TermsAcceptedAt)
	} else {
		s.Nil(user.TermsAcceptedAt)
	}
}

func (s *LegalTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.session(res)
}

func (s *LegalTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *LegalTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	if cookie == nil {
		res, err := s.Http(s.T()).Get(uri)
		s.Nil(err)

		return res
	}

	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *LegalTestSuite) post(cookie *http.Cookie, uri, form string) testinghttp.Response {
	request := s.Http(s.T())
	if cookie != nil {
		request = request.WithCookie(cookie)
	}

	res, err := request.
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(uri, strings.NewReader(form))
	s.Nil(err)

	return res
}

func (s *LegalTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
