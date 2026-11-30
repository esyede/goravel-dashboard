package feature

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type TwoFactorToggleTestSuite struct {
	suite.Suite
	tests.TestCase
	auth      *services.AuthService
	admins    *services.AdminAuthService
	settings  *services.SettingsService
	twoFactor *services.TwoFactorService
}

func TestTwoFactorToggleTestSuite(t *testing.T) {
	suite.Run(t, new(TwoFactorToggleTestSuite))
}

func (s *TwoFactorToggleTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.admins = services.NewAdminAuthService()
	s.settings = services.NewSettingsService()
	s.twoFactor = services.NewTwoFactorService()
}

// Default: the 2FA feature is off — pages 404 and nothing is prompted.
func (s *TwoFactorToggleTestSuite) TestDefaultsHideTwoFactor() {
	user := s.user("Budi", "budi@example.com")
	admin := s.admin("Root", "admin@saas.test")
	s.arm(user)
	s.arm(admin)

	cookie := s.login("budi@example.com")
	for _, path := range []string{
		"/settings/two-factor",
	} {
		s.get(cookie, path).AssertNotFound()
	}
	s.post(cookie, "/settings/two-factor/enable", "").AssertNotFound()
	s.post(cookie, "/settings/two-factor/disable", "code=000000").AssertNotFound()
	s.post(cookie, "/settings/two-factor/recovery-codes", "").AssertNotFound()

	// The profile page hides the entry point (the button is gated on the prop).
	s.NotContains(s.content(s.get(cookie, "/settings/profile")), `href="/settings/two-factor"`)

	// An armed account is not challenged while the feature is off.
	s.assertNotChallenged(false, "budi@example.com", "/dashboard")

	adminCookie := s.adminLogin("admin@saas.test")
	s.get(adminCookie, "/admin/settings/two-factor").AssertNotFound()
	s.post(adminCookie, "/admin/settings/two-factor/enable", "").AssertNotFound()
	s.assertNotChallenged(true, "admin@saas.test", "/admin/dashboard")

	// The shared challenge page bounces to the login.
	res := s.get(nil, "/login/2fa")
	res.AssertFound()
	s.Equal("/login", res.Headers().Get("Location"))

	// RequireAdminTwoFactor is inert while the feature is off (I16).
	s.Empty(s.settings.Update(map[string]string{"security.require_admin_2fa": "true"}))
	s.get(adminCookie, "/admin/dashboard").AssertOk()
}

// Flipping the switch on unlocks both sides.
func (s *TwoFactorToggleTestSuite) TestSwitchUnlocksTwoFactor() {
	s.user("Budi", "budi@example.com")
	s.admin("Root", "admin@saas.test")

	s.enableFeature()
	s.Equal("true", s.settings.String(nil, "security.two_factor_enabled"))

	cookie := s.login("budi@example.com")
	s.get(cookie, "/settings/two-factor").AssertOk()
	s.Contains(s.content(s.get(cookie, "/settings/profile")), `href="/settings/two-factor"`)

	adminCookie := s.adminLogin("admin@saas.test")
	s.get(adminCookie, "/admin/settings/two-factor").AssertOk()

	// Switching it back off hides everything again.
	s.Empty(s.settings.Update(map[string]string{"security.two_factor_enabled": "false"}))
	s.get(cookie, "/settings/two-factor").AssertNotFound()
	s.get(adminCookie, "/admin/settings/two-factor").AssertNotFound()
}

// The admin settings form owns the switch (§6).
func (s *TwoFactorToggleTestSuite) TestSwitchSavedFromAdminForm() {
	s.admin("Root", "admin@saas.test")
	cookie := s.adminLogin("admin@saas.test")

	form := url.Values{
		"name":               {"SaaS Starter"},
		"support_email":      {"help@saas.test"},
		"default_locale":     {"en"},
		"signup_enabled":     {"true"},
		"maintenance":        {"false"},
		"two_factor_enabled": {"true"},
		"require_admin_2fa":  {"false"},
	}.Encode()
	res := s.patch(cookie, "/admin/settings", form)
	res.AssertFound()

	var row models.Setting
	s.Nil(facades.Orm().Query().Where("key", "security.two_factor_enabled").FirstOrFail(&row))
	s.Equal("true", strings.Trim(string(row.Value), `"`))
}

func (s *TwoFactorToggleTestSuite) enableFeature() {
	s.Empty(s.settings.Update(map[string]string{"security.two_factor_enabled": "true"}))
}

// Coherence: require_admin_2fa never persists while the feature is off.
func (s *TwoFactorToggleTestSuite) TestRequireAdminTwoFANeverStoredWhileFeatureOff() {
	s.admin("Root", "admin@saas.test")
	cookie := s.adminLogin("admin@saas.test")

	form := url.Values{
		"name":               {"SaaS Starter"},
		"support_email":      {"help@saas.test"},
		"default_locale":     {"en"},
		"signup_enabled":     {"true"},
		"maintenance":        {"false"},
		"two_factor_enabled": {"false"},
		"require_admin_2fa":  {"true"},
	}.Encode()
	s.patch(cookie, "/admin/settings", form).AssertFound()

	s.Equal("false", s.settings.String(nil, "security.require_admin_2fa"))
}

// assertNotChallenged logs in through a magic link and expects no 2FA bounce.
func (s *TwoFactorToggleTestSuite) assertNotChallenged(asAdmin bool, email, want string) {
	path := "/login/magic/"

	if asAdmin {
		raw, err := s.admins.RequestMagicLink(email)
		s.Nil(err)
		path = "/admin/login/magic/" + raw
	} else {
		raw, err := s.auth.RequestMagicLink(email)
		s.Nil(err)
		path += raw
	}

	res := s.mustGet(nil, path)
	res.AssertFound()
	s.Equal(want, res.Headers().Get("Location"))
}

func (s *TwoFactorToggleTestSuite) arm(account services.TwoFactorAccount) {
	secret, _, err := s.twoFactor.Setup(account, "armed@example.com")
	s.Nil(err)

	code, err := totp.GenerateCode(secret, time.Now().Add(-30*time.Second))
	s.Nil(err)

	codes, err := s.twoFactor.Confirm(account, code)
	s.Nil(err)
	s.Len(codes, 8)
}

func (s *TwoFactorToggleTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *TwoFactorToggleTestSuite) admin(name, email string) *models.Admin {
	admin := &models.Admin{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

func (s *TwoFactorToggleTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res := s.mustGet(nil, "/login/magic/"+raw)
	res.AssertFound()

	return s.session(res)
}

func (s *TwoFactorToggleTestSuite) adminLogin(email string) *http.Cookie {
	raw, err := s.admins.RequestMagicLink(email)
	s.Nil(err)

	res := s.mustGet(nil, "/admin/login/magic/"+raw)
	res.AssertFound()

	return s.session(res)
}

func (s *TwoFactorToggleTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *TwoFactorToggleTestSuite) mustGet(cookie *http.Cookie, uri string) testinghttp.Response {
	if cookie == nil {
		res, err := s.Http(s.T()).Get(uri)
		s.Nil(err)

		return res
	}

	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *TwoFactorToggleTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	return s.mustGet(cookie, uri)
}

func (s *TwoFactorToggleTestSuite) post(cookie *http.Cookie, uri, form string) testinghttp.Response {
	request := s.Http(s.T()).WithCookie(cookie)
	res, err := request.
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(uri, strings.NewReader(form))
	s.Nil(err)

	return res
}

func (s *TwoFactorToggleTestSuite) patch(cookie *http.Cookie, uri, form string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(uri, strings.NewReader(form))
	s.Nil(err)

	return res
}

func (s *TwoFactorToggleTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	return strings.ReplaceAll(body, `\/`, "/")
}
