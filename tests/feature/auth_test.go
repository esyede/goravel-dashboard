package feature

import (
	"net/url"
	"strings"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/tests"
)

type AuthFlowTestSuite struct {
	tests.FeatureSuite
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

	follow, err := s.Http(s.T()).WithCookie(s.SessionCookie(res.Cookies())).Get("/login")
	s.Nil(err)
	follow.AssertSee([]string{`id="email-error"`}, false)
}

func (s *AuthFlowTestSuite) TestMagicLinkFlow() {
	s.Nil(facades.Orm().Query().Create(&models.User{Email: "ayu@example.com", Locale: "en"}))
	form := url.Values{"email": {"Ayu@Example.com"}}.Encode()
	res, err := s.Http(s.T()).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/login/magic-link", strings.NewReader(form))
	s.Nil(err)
	res.AssertFound()

	follow, err := s.Http(s.T()).WithCookie(s.SessionCookie(res.Cookies())).Get("/login")
	s.Nil(err)
	follow.AssertSee([]string{`data-login-sent`}, false)

	raw, err := s.auth.RequestMagicLink("ayu@example.com")
	s.Nil(err)

	res, err = s.Http(s.T()).Post("/login/magic/"+raw, nil)
	s.Nil(err)
	res.AssertFound()

	loggedIn, err := s.Http(s.T()).WithCookie(s.SessionCookie(res.Cookies())).Get("/login")
	s.Nil(err)
	loggedIn.AssertFound()

	var user models.User
	s.Nil(facades.Orm().Query().Where("email", "ayu@example.com").FirstOrFail(&user))
	s.NotNil(user.EmailVerifiedAt)
}

// Opening a link (GET, as mail scanners do) only shows the confirm page;
// the link stays usable until the visitor presses Continue (POST).
func (s *AuthFlowTestSuite) TestOpeningALinkDoesNotUseIt() {
	s.User("Ayu", "ayu@example.com")
	raw, err := s.auth.RequestMagicLink("ayu@example.com")
	s.Nil(err)

	for range 2 {
		page, err := s.Http(s.T()).Get("/login/magic/" + raw)
		s.Nil(err)
		page.AssertOk()
		body := s.Content(page)
		s.Contains(body, `data-magic-confirm`)
		s.Contains(body, "ayu@example.com")
		s.Contains(body, `action="/login/magic/`+raw+`"`)
		s.Equal("no-store", page.Headers().Get("Cache-Control"))
	}

	s.ConsumeMagic(nil, "/login/magic/"+raw).AssertFound()

	used, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	used.AssertFound()
	s.Equal("/login", used.Headers().Get("Location"), "a used link no longer shows the page")
}

func (s *AuthFlowTestSuite) TestBadLinkFlashesError() {
	res, err := s.Http(s.T()).Post("/login/magic/deadbeef", nil)
	s.Nil(err)
	res.AssertFound()

	follow, err := s.Http(s.T()).WithCookie(s.SessionCookie(res.Cookies())).Get("/login")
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

	res, err := s.Http(s.T()).Post("/login/magic/"+raw, nil)
	s.Nil(err)
	res.AssertFound()
	cookie := s.SessionCookie(res.Cookies())

	dashboard, err := s.Http(s.T()).WithCookie(cookie).Get("/dashboard")
	s.Nil(err)
	dashboard.AssertFound()
	s.Contains(dashboard.Headers().Get("Location"), "/teams/")
	s.Contains(dashboard.Headers().Get("Location"), "/dashboard")

	out, err := s.Http(s.T()).WithCookie(cookie).Post("/logout", nil)
	s.Nil(err)
	out.AssertFound()
	cookie = s.SessionCookie(out.Cookies())

	guest, err := s.Http(s.T()).WithCookie(cookie).Get("/dashboard")
	s.Nil(err)
	guest.AssertFound()
}

// An account still without a name or the terms goes through onboarding.
func (s *AuthFlowTestSuite) TestOnboardingFlow() {
	s.Nil(facades.Orm().Query().Create(&models.User{Email: "baru@example.com", Locale: "en"}))
	raw, err := s.auth.RequestMagicLink("baru@example.com")
	s.Nil(err)

	res, err := s.Http(s.T()).Post("/login/magic/"+raw, nil)
	s.Nil(err)
	res.AssertFound()
	cookie := s.SessionCookie(res.Cookies())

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

// postForm sends a form without a session and returns the response.
func (s *AuthFlowTestSuite) postForm(uri string, form url.Values) testinghttp.Response {
	res := s.PostForm(nil, uri, form.Encode())
	res.AssertFound()

	return res
}

func (s *AuthFlowTestSuite) tokens(where string, args ...any) int64 {
	count, err := facades.Orm().Query().Model(&models.AuthToken{}).Where(where, args...).Count()
	s.Nil(err)

	return count
}

func mailTo(mails []string, email string) []string {
	var found []string
	for _, mail := range mails {
		if strings.Contains(mail, `"`+email+`"`) {
			found = append(found, mail)
		}
	}

	return found
}

// The login form mails an account its login link and an unknown address a
// pointer to the register form, with no token; the answer is the same.
func (s *AuthFlowTestSuite) TestLoginMailsLinkOrRegisterHint() {
	s.User("Ayu", "member@example.com")
	mails := s.QueueMails()

	for _, email := range []string{"Member@Example.com", "new@example.com"} {
		res := s.postForm("/login/magic-link", url.Values{"email": {email}})
		s.Equal("/login", res.Headers().Get("Location"))
		s.Contains(s.Content(s.Get(s.SessionCookie(res.Cookies()), "/login")), "data-login-sent")
	}

	member := mailTo(mails(), "member@example.com")
	s.Require().Len(member, 1)
	s.Contains(member[0], "/login/magic/")
	unknown := mailTo(mails(), "new@example.com")
	s.Require().Len(unknown, 1)
	s.Contains(unknown[0], support.AppURL()+"/register")
	s.NotContains(unknown[0], "/login/magic/")

	s.Equal(int64(1), s.tokens("email = ? AND purpose = ?", "member@example.com", services.PurposeLogin))
	s.Equal(int64(0), s.tokens("email = ?", "new@example.com"))
}

func (s *AuthFlowTestSuite) TestLoginPageLinksToRegister() {
	s.Contains(s.Content(s.Get(nil, "/login")), `href="/register"`)

	page := s.Get(nil, "/register")
	page.AssertOk()
	body := s.Content(page)
	s.Contains(body, "Create an account")
	s.Contains(body, `name="terms"`)
	s.Contains(body, `name="name"`)
	s.Contains(body, `href="/login"`)
}

// The register form mails a signup link that carries the name; no account
// exists until the link is used.
func (s *AuthFlowTestSuite) TestRegisterMailsSignupLink() {
	mails := s.QueueMails()

	res := s.postForm("/register", url.Values{"name": {" Taylor "}, "email": {"Fresh@Example.com"}, "terms": {"1"}})
	s.Equal("/register", res.Headers().Get("Location"))
	s.Contains(s.Content(s.Get(s.SessionCookie(res.Cookies()), "/register")), "data-register-sent")

	sent := mailTo(mails(), "fresh@example.com")
	s.Require().Len(sent, 1)
	s.Contains(sent[0], "/login/magic/")

	var token models.AuthToken
	s.Nil(facades.Orm().Query().Where("email", "fresh@example.com").FirstOrFail(&token))
	s.Equal(services.PurposeSignup, token.Purpose)
	s.Require().NotNil(token.Name)
	s.Equal("Taylor", *token.Name)

	users, err := facades.Orm().Query().Model(&models.User{}).Where("email", "fresh@example.com").Count()
	s.Nil(err)
	s.Equal(int64(0), users)
}

// A taken address gets its login link from the register form, never a
// signup link, and the same answer.
func (s *AuthFlowTestSuite) TestRegisterWithTakenAddressMailsLoginLink() {
	s.User("Taken", "taken@example.com")
	mails := s.QueueMails()

	res := s.postForm("/register", url.Values{"name": {"Someone"}, "email": {"taken@example.com"}, "terms": {"1"}})
	s.Equal("/register", res.Headers().Get("Location"))
	s.Contains(s.Content(s.Get(s.SessionCookie(res.Cookies()), "/register")), "data-register-sent")

	s.Len(mailTo(mails(), "taken@example.com"), 1)
	s.Equal(int64(1), s.tokens("email = ? AND purpose = ?", "taken@example.com", services.PurposeLogin))
	s.Equal(int64(0), s.tokens("purpose = ?", services.PurposeSignup))
}

func (s *AuthFlowTestSuite) TestRegisterNeedsNameAndTerms() {
	res := s.postForm("/register", url.Values{"name": {""}, "email": {"fresh@example.com"}})
	s.Equal("/register", res.Headers().Get("Location"))

	body := s.Content(s.Get(s.SessionCookie(res.Cookies()), "/register"))
	s.Contains(body, `id="name-error"`)
	s.Contains(body, `id="terms-error"`)
	s.Contains(body, `value="fresh@example.com"`, "the form keeps what was typed")
	s.Equal(int64(0), s.tokens("1 = 1"))
}

func (s *AuthFlowTestSuite) TestLoginLinkNeverMakesAnAccount() {
	raw, err := s.auth.RequestMagicLink("stranger@example.com")
	s.Nil(err)

	res := s.ConsumeMagic(nil, "/login/magic/"+raw)
	res.AssertFound()
	s.Equal("/login", res.Headers().Get("Location"))
	s.Contains(s.Content(s.Get(s.SessionCookie(res.Cookies()), "/login")), alerted("danger", "auth.invalid_link"))

	users, err := facades.Orm().Query().Model(&models.User{}).Count()
	s.Nil(err)
	s.Equal(int64(0), users)
}

// A signup link makes the account with the name, the terms, its own team
// and a user.registered entry, and skips onboarding.
func (s *AuthFlowTestSuite) TestSignupLinkMakesAccountAndSkipsOnboarding() {
	raw, err := s.auth.RequestSignupLink("fresh@example.com", "Taylor")
	s.Nil(err)

	confirm := s.Get(nil, "/login/magic/"+raw)
	confirm.AssertOk()
	s.Contains(s.Content(confirm), "Create account")
	s.Contains(s.Content(confirm), "Finish creating your account")

	res := s.ConsumeMagic(nil, "/login/magic/"+raw)
	res.AssertFound()
	s.Equal("/dashboard", res.Headers().Get("Location"))
	cookie := s.SessionCookie(res.Cookies())

	dashboard := s.Get(cookie, "/dashboard")
	dashboard.AssertFound()
	s.Contains(dashboard.Headers().Get("Location"), "/teams/", "no detour through onboarding")

	var user models.User
	s.Nil(facades.Orm().Query().Where("email", "fresh@example.com").FirstOrFail(&user))
	s.Equal("Taylor", user.Name)
	s.Equal("en", user.Locale)
	s.NotNil(user.EmailVerifiedAt)
	s.NotNil(user.TermsAcceptedAt)
	team := services.TeamOf(&user)
	s.Require().NotNil(team)
	s.Equal(user.ID, team.OwnerID)

	for _, action := range []string{"user.registered", "team.create"} {
		logged, err := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", action).Count()
		s.Nil(err)
		s.Equal(int64(1), logged, action)
	}
}

// The account takes the visitor's language.
func (s *AuthFlowTestSuite) TestSignupTakesTheVisitorLocale() {
	switched := s.Get(nil, "/locale/id")
	cookie := s.SessionCookie(switched.Cookies())
	raw, err := s.auth.RequestSignupLink("fresh@example.com", "Taylor")
	s.Nil(err)

	s.ConsumeMagic(cookie, "/login/magic/"+raw).AssertFound()

	var user models.User
	s.Nil(facades.Orm().Query().Where("email", "fresh@example.com").FirstOrFail(&user))
	s.Equal("id", user.Locale)
}

func (s *AuthFlowTestSuite) TestSignupLinkWorksOnlyOnce() {
	raw, err := s.auth.RequestSignupLink("once@example.com", "Once")
	s.Nil(err)

	first := s.ConsumeMagic(nil, "/login/magic/"+raw)
	s.Equal("/dashboard", first.Headers().Get("Location"))
	second := s.ConsumeMagic(nil, "/login/magic/"+raw)
	s.Equal("/login", second.Headers().Get("Location"))
}

// Closed signups: the register form redirects, an unknown address gets no
// mail from the login form, and an old signup link is refused.
func (s *AuthFlowTestSuite) TestClosedSignups() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"auth.signup_enabled": "false"}))
	mails := s.QueueMails()

	for _, res := range []testinghttp.Response{s.Get(nil, "/register"), s.PostForm(nil, "/register", url.Values{"name": {"X"}, "email": {"x@example.com"}, "terms": {"1"}}.Encode())} {
		res.AssertFound()
		s.Equal("/login", res.Headers().Get("Location"))
		s.Contains(s.Content(s.Get(s.SessionCookie(res.Cookies()), "/login")), alerted("danger", "auth.signup_disabled"))
	}
	s.NotContains(s.Content(s.Get(nil, "/login")), `href="/register"`)

	res := s.postForm("/login/magic-link", url.Values{"email": {"stranger@example.com"}})
	s.Contains(s.Content(s.Get(s.SessionCookie(res.Cookies()), "/login")), "data-login-sent")
	s.Empty(mails(), "no register hint while signups are closed")

	raw, err := s.auth.RequestSignupLink("stranger@example.com", "Stranger")
	s.Nil(err)
	refused := s.ConsumeMagic(nil, "/login/magic/"+raw)
	s.Equal("/login", refused.Headers().Get("Location"))
	s.Contains(s.Content(s.Get(s.SessionCookie(refused.Cookies()), "/login")), alerted("danger", "auth.signup_disabled"))
}

// Link lifetimes follow the Login protection settings: the mail, the
// login page's sent state and the tokens' expiry.
func (s *AuthFlowTestSuite) TestLinkLifetimesFollowLoginProtectionSettings() {
	s.Empty(services.NewSettingsService().Update(map[string]string{
		"login.link_minutes": "45", "login.email_change_minutes": "90",
	}))
	user := s.User("Ayu", "member@example.com")
	mails := s.QueueMails()

	res := s.postForm("/login/magic-link", url.Values{"email": {"member@example.com"}})
	sent := mailTo(mails(), "member@example.com")
	s.Require().Len(sent, 1)
	s.Contains(sent[0], "expires in 45 minutes")
	s.Contains(s.Content(s.Get(s.SessionCookie(res.Cookies()), "/login")), "It expires in 45 minutes.")

	var login models.AuthToken
	s.Nil(facades.Orm().Query().Where("email = ? AND purpose = ?", "member@example.com", services.PurposeLogin).FirstOrFail(&login))
	left := login.ExpiresAt.Timestamp() - carbon.Now().Timestamp()
	s.InDelta(45*60, left, 60, "%d seconds left", left)

	_, err := s.auth.RequestEmailChange(user, "new@example.com")
	s.Nil(err)
	var change models.AuthToken
	s.Nil(facades.Orm().Query().Where("purpose = ?", services.PurposeEmailChange).FirstOrFail(&change))
	left = change.ExpiresAt.Timestamp() - carbon.Now().Timestamp()
	s.InDelta(90*60, left, 60, "%d seconds left", left)
}
