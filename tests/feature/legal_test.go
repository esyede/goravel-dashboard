package feature

import (
	"net/http"
	"net/url"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type LegalTestSuite struct {
	tests.FeatureSuite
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
	terms := s.Content(s.Get(nil, "/terms"))
	s.Get(nil, "/terms").AssertOk()
	s.Contains(terms, "Terms of Service")

	privacy := s.Content(s.Get(nil, "/privacy"))
	s.Get(nil, "/privacy").AssertOk()
	s.Contains(privacy, "Privacy Policy")

	// The footer links are server-rendered on public pages (M13-1), while the
	// routes they point to are probed above.
	login := s.Content(s.Get(nil, "/login"))
	s.Contains(login, `href="/terms"`)
	s.Contains(login, `href="/privacy"`)

	// Switched locale serves the localized content (D5).
	res, err := s.Http(s.T()).Get("/locale/id")
	s.Nil(err)
	cookie := s.session(res)

	s.Contains(s.Content(s.Get(cookie, "/terms")), "Ketentuan Layanan")
	s.Contains(s.Content(s.Get(cookie, "/privacy")), "Kebijakan Privasi")
}

func (s *LegalTestSuite) TestPublicPagesShareNavigationAndSignupState() {
	for _, path := range []string{"/", "/faq", "/terms", "/privacy"} {
		body := s.Content(s.Get(nil, path))
		s.Contains(body, `href="/#features"`)
		s.Contains(body, `class="site-nav-action site-nav-signup" href="/register"`)
	}
	s.Contains(s.Content(s.Get(nil, "/terms")), `href="/terms" aria-current="page">Terms`)
	s.Empty(services.NewSettingsService().Update(map[string]string{"auth.signup_enabled": "false"}))
	s.NotContains(s.Content(s.Get(nil, "/terms")), "site-nav-signup")
}

// A visitor without a session cookie reads the legal pages without one being
// started (no session file per crawler hit); the sign-in page still needs
// its session for the form's CSRF token.
func (s *LegalTestSuite) TestLegalPagesStartNoSessionForNewVisitors() {
	for _, path := range []string{"/", "/faq", "/terms", "/privacy"} {
		res := s.Get(nil, path)
		res.AssertOk()
		s.Empty(res.Headers().Values("Set-Cookie"), path)
	}
	s.NotEmpty(s.Get(nil, "/login").Headers().Values("Set-Cookie"))
}

// Acceptance M13-1: an account without a name or consent cannot skip
// onboarding.
func (s *LegalTestSuite) TestOnboardingRequiresConsent() {
	s.Nil(facades.Orm().Query().Create(&models.User{Email: "baru@example.com", Locale: "en"}))
	raw, err := s.auth.RequestMagicLink("baru@example.com")
	s.Nil(err)

	res, err := s.Http(s.T()).Post("/login/magic/"+raw, nil)
	s.Nil(err)
	res.AssertFound()
	cookie := s.session(res)

	// Without the checkbox the account stays unfinished.
	form := url.Values{"name": {"Ayu"}, "locale": {"id"}}.Encode()
	done := s.PostForm(cookie, "/onboarding", form)
	done.AssertFound()
	s.Equal("/onboarding", done.Headers().Get("Location"))

	s.assertConsent("baru@example.com", false)

	blocked := s.Get(cookie, "/dashboard")
	blocked.AssertFound()
	s.Equal("/onboarding", blocked.Headers().Get("Location"))

	// Legal pages stay reachable while gated (§4.3).
	s.Get(cookie, "/terms").AssertOk()
	s.Get(cookie, "/privacy").AssertOk()

	form = url.Values{"name": {"Ayu"}, "locale": {"id"}, "terms": {"1"}}.Encode()
	done = s.PostForm(cookie, "/onboarding", form)
	done.AssertFound()
	s.Equal("/dashboard", done.Headers().Get("Location"))

	s.assertConsent("baru@example.com", true)
}

// M13-1: a named account without consent is still confined to onboarding.
func (s *LegalTestSuite) TestNamedUserWithoutConsentIsGated() {
	user := &models.User{Name: "Budi", Email: "budi@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	cookie := s.MemberLogin("budi@example.com")

	for _, path := range []string{"/dashboard", "/settings/profile", "/notifications"} {
		res := s.Get(cookie, path)
		res.AssertFound()
		s.Equal("/onboarding", res.Headers().Get("Location"))
	}

	s.Get(cookie, "/terms").AssertOk()

	// Granting consent opens the app.
	form := url.Values{"name": {"Budi"}, "locale": {"en"}, "terms": {"1"}}.Encode()
	s.PostForm(cookie, "/onboarding", form).AssertFound()

	res := s.Get(cookie, "/settings/profile")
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

func (s *LegalTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}
