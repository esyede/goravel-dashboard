package feature

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

// fakeSiteverify stands in for Cloudflare: token "pass" succeeds, any other
// is rejected; status != 200 simulates an outage.
type fakeSiteverify struct {
	*httptest.Server
	mu     sync.Mutex
	status int
	calls  []url.Values
}

func newFakeSiteverify() *fakeSiteverify {
	f := &fakeSiteverify{status: http.StatusOK}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		f.calls = append(f.calls, r.PostForm)
		status := f.status
		f.mu.Unlock()
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		ok := r.PostForm.Get("response") == "pass"
		body := map[string]any{"success": ok, "error-codes": []string{}}
		if !ok {
			body["error-codes"] = []string{"invalid-input-response"}
		}
		_ = json.NewEncoder(w).Encode(body)
	}))

	return f
}

type TurnstileTestSuite struct {
	tests.FeatureSuite
	cloudflare *fakeSiteverify
	verifyURL  string
}

func TestTurnstileTestSuite(t *testing.T) {
	suite.Run(t, new(TurnstileTestSuite))
}

func (s *TurnstileTestSuite) SetupSuite() {
	s.cloudflare = newFakeSiteverify()
	s.verifyURL = services.TurnstileVerifyURL
	services.TurnstileVerifyURL = s.cloudflare.URL
}

func (s *TurnstileTestSuite) TearDownSuite() {
	services.TurnstileVerifyURL = s.verifyURL
	s.cloudflare.Close()
}

func (s *TurnstileTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.cloudflare.mu.Lock()
	s.cloudflare.status, s.cloudflare.calls = http.StatusOK, nil
	s.cloudflare.mu.Unlock()
	// Only an account gets a link from the login form.
	s.User("Ayu", "ayu@example.com")
}

func (s *TurnstileTestSuite) configure(enabled bool, siteKey, secret string) {
	s.Empty(services.NewSettingsService().Update(map[string]string{
		services.FeatureSettingKey(services.FeatureTurnstile): map[bool]string{true: "true", false: "false"}[enabled],
		"turnstile.site_key":   siteKey,
		"turnstile.secret_key": secret,
	}))
}

// login posts the member login form and returns the page it lands on.
func (s *TurnstileTestSuite) login(form url.Values) string {
	res := s.PostForm(nil, "/login/magic-link", form.Encode())
	res.AssertFound()

	return s.Content(s.Get(s.SessionCookie(res.Cookies()), "/login"))
}

func (s *TurnstileTestSuite) linksFor(email string) int64 {
	count, err := facades.Orm().Query().Model(&models.AuthToken{}).Where("email", email).Count()
	s.Nil(err)

	return count
}

// Off by default: no widget, no call to Cloudflare, links go out.
func (s *TurnstileTestSuite) TestOffByDefault() {
	s.False(services.FeatureEnabled(nil, services.FeatureTurnstile))
	s.NotContains(s.Content(s.Get(nil, "/login")), "data-turnstile")

	s.Contains(s.login(url.Values{"email": {"ayu@example.com"}}), "data-login-sent")
	s.Equal(int64(1), s.linksFor("ayu@example.com"))
	s.Empty(s.cloudflare.calls)
}

// Switched on without both keys it cannot challenge anyone: the login keeps
// working instead of locking every member out.
func (s *TurnstileTestSuite) TestOnWithoutKeysDoesNotChallenge() {
	s.configure(true, "site-key", "")
	s.NotContains(s.Content(s.Get(nil, "/login")), "data-turnstile")
	s.Contains(s.login(url.Values{"email": {"ayu@example.com"}}), "data-login-sent")
	s.Empty(s.cloudflare.calls)
}

// On with keys: the widget renders, a missing or rejected token mails
// nothing, a valid one is checked with the secret and the visitor's IP.
func (s *TurnstileTestSuite) TestChallengesTheMemberLogin() {
	s.configure(true, "site-key", "secret-key")
	page := s.Content(s.Get(nil, "/login"))
	s.Contains(page, `data-turnstile="site-key"`)
	s.Contains(page, `data-language="en"`)

	s.Contains(s.login(url.Values{"email": {"ayu@example.com"}}), "Please complete the security check")
	s.Empty(s.cloudflare.calls, "no token: Cloudflare is not asked")

	s.Contains(s.login(url.Values{"email": {"ayu@example.com"}, services.TurnstileField: {"bot"}}), "Please complete the security check")
	s.Equal(int64(0), s.linksFor("ayu@example.com"))

	s.Contains(s.login(url.Values{"email": {"ayu@example.com"}, services.TurnstileField: {"pass"}}), "data-login-sent")
	s.Equal(int64(1), s.linksFor("ayu@example.com"))
	s.Require().Len(s.cloudflare.calls, 2)
	s.Equal("secret-key", s.cloudflare.calls[1].Get("secret"))
	s.Equal("pass", s.cloudflare.calls[1].Get("response"))
	s.NotEmpty(s.cloudflare.calls[1].Get("remoteip"))
}

// The register form is challenged the same way, and a failure goes back to
// it, not to the login page.
func (s *TurnstileTestSuite) TestChallengesTheRegisterForm() {
	s.configure(true, "site-key", "secret-key")
	s.Contains(s.Content(s.Get(nil, "/register")), `data-turnstile="site-key"`)

	form := url.Values{"name": {"Fresh"}, "email": {"fresh@example.com"}, "terms": {"1"}, services.TurnstileField: {"bot"}}
	res := s.PostForm(nil, "/register", form.Encode())
	res.AssertFound()
	s.Equal("/register", res.Headers().Get("Location"))
	s.Contains(s.Content(s.Get(s.SessionCookie(res.Cookies()), "/register")), "Please complete the security check")
	s.Equal(int64(0), s.linksFor("fresh@example.com"))

	form.Set(services.TurnstileField, "pass")
	res = s.PostForm(nil, "/register", form.Encode())
	s.Equal("/register", res.Headers().Get("Location"))
	s.Equal(int64(1), s.linksFor("fresh@example.com"))
}

// Cloudflare down: the request is refused (fail closed) with its own message.
func (s *TurnstileTestSuite) TestCloudflareDownRefuses() {
	s.configure(true, "site-key", "secret-key")
	s.cloudflare.mu.Lock()
	s.cloudflare.status = http.StatusBadGateway
	s.cloudflare.mu.Unlock()

	s.Contains(s.login(url.Values{"email": {"ayu@example.com"}, services.TurnstileField: {"pass"}}), "security check is not available")
	s.Equal(int64(0), s.linksFor("ayu@example.com"))
}

// Requests that fail the challenge do not count against the address: a bot
// without a token cannot keep a member from getting a link.
func (s *TurnstileTestSuite) TestFailedChallengesDoNotUseTheAddressQuota() {
	s.configure(true, "site-key", "secret-key")
	for i := 0; i < 8; i++ {
		s.PostForm(nil, "/login/magic-link", url.Values{"email": {"ayu@example.com"}, services.TurnstileField: {"bot"}}.Encode()).AssertFound()
	}

	s.Contains(s.login(url.Values{"email": {"ayu@example.com"}, services.TurnstileField: {"pass"}}), "data-login-sent")
	s.Equal(int64(1), s.linksFor("ayu@example.com"))
}

// The member and admin logins keep separate buckets: flooding the member
// form with an admin's address leaves the admin login working.
func (s *TurnstileTestSuite) TestMemberFloodDoesNotBlockAdminLogin() {
	s.Admin("Root", "admin@saas.test")
	for i := 0; i < 6; i++ {
		s.PostForm(nil, "/login/magic-link", url.Values{"email": {"admin@saas.test"}}.Encode())
	}
	s.PostForm(nil, "/login/magic-link", url.Values{"email": {"admin@saas.test"}}.Encode()).AssertTooManyRequests()

	s.PostForm(nil, "/admin/login/magic-link", url.Values{"email": {"admin@saas.test"}}.Encode()).AssertFound()
	count, err := facades.Orm().Query().Model(&models.AdminAuthToken{}).Count()
	s.Nil(err)
	s.Equal(int64(1), count)
}

// The admin login is never challenged: a wrong key must not lock admins
// out of the panel where it is fixed.
func (s *TurnstileTestSuite) TestAdminLoginIsNeverChallenged() {
	s.configure(true, "site-key", "secret-key")
	s.Admin("Root", "admin@saas.test")
	s.NotContains(s.Content(s.Get(nil, "/admin/login")), "data-turnstile")

	res := s.PostForm(nil, "/admin/login/magic-link", url.Values{"email": {"admin@saas.test"}}.Encode())
	res.AssertFound()
	count, err := facades.Orm().Query().Model(&models.AdminAuthToken{}).Count()
	s.Nil(err)
	s.Equal(int64(1), count)
	s.Empty(s.cloudflare.calls)
}

// The feature shows on Settings › Features with its two fields; the secret
// is stored encrypted.
func (s *TurnstileTestSuite) TestAdminSettings() {
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")
	s.Contains(s.Content(s.Get(admin, "/admin/features")), `data-feature-settings="turnstile"`)

	modal := s.Content(s.Get(admin, "/admin/features/turnstile/settings"))
	s.Contains(modal, `name="turnstile__site_key"`)
	s.Contains(modal, `name="turnstile__secret_key"`)

	s.PatchForm(admin, "/admin/features/turnstile/settings", "turnstile__site_key=0x4AAA&turnstile__secret_key=0x4BBB").AssertStatus(303)
	settings := services.NewSettingsService()
	s.Equal("0x4AAA", settings.String(nil, "turnstile.site_key"))
	s.Equal("0x4BBB", settings.String(nil, "turnstile.secret_key"))
	var row models.Setting
	s.Nil(facades.Orm().Query().Where("key", "turnstile.secret_key").FirstOrFail(&row))
	s.NotContains(string(row.Value), "0x4BBB", "secret encrypted at rest")
}
