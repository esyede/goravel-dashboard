package feature

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type TwoFactorToggleTestSuite struct {
	tests.FeatureSuite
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

// With the 2FA feature off (it is on by default), pages 404 and nothing is
// prompted.
func (s *TwoFactorToggleTestSuite) TestSwitchedOffHidesTwoFactor() {
	s.User("Budi", "budi@example.com")
	s.Admin("Root", "admin@saas.test")
	s.Empty(s.settings.Update(map[string]string{"security.two_factor_enabled": "false"}))

	cookie := s.MemberLogin("budi@example.com")
	s.get(cookie, "/settings/two-factor").AssertNotFound()
	s.PostForm(cookie, "/settings/two-factor/enable", "").AssertNotFound()
	s.PostForm(cookie, "/settings/two-factor/disable", "code=000000").AssertNotFound()
	s.PostForm(cookie, "/settings/two-factor/recovery-codes", "").AssertNotFound()

	// The profile page hides the entry point (the button is gated on the prop).
	s.NotContains(s.Content(s.get(cookie, "/settings/profile")), `href="/settings/two-factor"`)
	s.assertNotChallenged(false, "budi@example.com", "/dashboard")

	adminCookie := s.AdminLogin("admin@saas.test")
	s.get(adminCookie, "/admin/settings/two-factor").AssertNotFound()
	s.PostForm(adminCookie, "/admin/settings/two-factor/enable", "").AssertNotFound()
	s.assertNotChallenged(true, "admin@saas.test", "/admin/dashboard")

	// The shared challenge page bounces to the login.
	res := s.get(nil, "/login/2fa")
	res.AssertFound()
	s.Equal("/login", res.Headers().Get("Location"))

	// RequireAdminTwoFactor is inert while the feature is off (I16).
	s.Empty(s.settings.Update(map[string]string{"security.require_admin_2fa": "true"}))
	s.get(adminCookie, "/admin/dashboard").AssertOk()
}

// Switching the feature off hides enrolment only: accounts that already
// rely on 2FA are still challenged and can still manage it (one admin
// flipping a setting must not drop everyone's second factor).
func (s *TwoFactorToggleTestSuite) TestSwitchOffKeepsEnrolledAccountsProtected() {
	user := s.User("Budi", "budi@example.com")
	admin := s.Admin("Root", "admin@saas.test")
	s.arm(user)
	s.arm(admin)
	s.Empty(s.settings.Update(map[string]string{"security.two_factor_enabled": "false"}))

	s.assertNotChallenged(false, "budi@example.com", "/login/2fa")
	s.assertNotChallenged(true, "admin@saas.test", "/login/2fa")

	challenge := s.ConsumeMagic(nil, s.magicPath(false, "budi@example.com"))
	page := s.get(s.SessionCookie(challenge.Cookies()), "/login/2fa")
	page.AssertOk()

	// Signed in (the test bypass below): the 2FA page stays reachable.
	cookie := s.loginBypassingChallenge(user)
	s.get(cookie, "/settings/two-factor").AssertOk()
	s.PostForm(cookie, "/settings/two-factor/enable", "").AssertNotFound()
}

// Flipping the switch on unlocks both sides.
func (s *TwoFactorToggleTestSuite) TestSwitchUnlocksTwoFactor() {
	s.User("Budi", "budi@example.com")
	s.Admin("Root", "admin@saas.test")

	s.enableFeature()
	s.Equal("true", s.settings.String(nil, "security.two_factor_enabled"))

	cookie := s.MemberLogin("budi@example.com")
	s.get(cookie, "/settings/two-factor").AssertOk()
	s.Contains(s.Content(s.get(cookie, "/settings/profile")), `href="/settings/two-factor"`)

	adminCookie := s.AdminLogin("admin@saas.test")
	s.get(adminCookie, "/admin/settings/two-factor").AssertOk()

	// Switching it back off hides everything again.
	s.Empty(s.settings.Update(map[string]string{"security.two_factor_enabled": "false"}))
	s.get(cookie, "/settings/two-factor").AssertNotFound()
	s.get(adminCookie, "/admin/settings/two-factor").AssertNotFound()
}

// The admin settings form owns the switch (§6).
func (s *TwoFactorToggleTestSuite) TestSwitchSavedFromAdminForm() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	form := url.Values{
		"name":               {"Goravel Dashboard"},
		"support_email":      {"help@saas.test"},
		"default_locale":     {"en"},
		"signup_enabled":     {"true"},
		"maintenance":        {"false"},
		"two_factor_enabled": {"true"},
		"require_admin_2fa":  {"false"},
	}.Encode()
	res := s.PatchForm(cookie, "/admin/settings", form)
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
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	form := url.Values{
		"name":               {"Goravel Dashboard"},
		"support_email":      {"help@saas.test"},
		"default_locale":     {"en"},
		"signup_enabled":     {"true"},
		"maintenance":        {"false"},
		"two_factor_enabled": {"false"},
		"require_admin_2fa":  {"true"},
	}.Encode()
	s.PatchForm(cookie, "/admin/settings", form).AssertFound()

	s.Equal("false", s.settings.String(nil, "security.require_admin_2fa"))
}

// assertNotChallenged logs in through a magic link and expects to land on
// want (/login/2fa when the account is challenged).
func (s *TwoFactorToggleTestSuite) assertNotChallenged(asAdmin bool, email, want string) {
	res := s.ConsumeMagic(nil, s.magicPath(asAdmin, email))
	res.AssertFound()
	s.Equal(want, res.Headers().Get("Location"))
}

func (s *TwoFactorToggleTestSuite) magicPath(asAdmin bool, email string) string {
	if asAdmin {
		raw, err := s.admins.RequestMagicLink(email)
		s.Nil(err)
		return "/admin/login/magic/" + raw
	}
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	return "/login/magic/" + raw
}

// loginBypassingChallenge passes the 2FA challenge with a fresh code.
func (s *TwoFactorToggleTestSuite) loginBypassingChallenge(user *models.User) *http.Cookie {
	pending := s.SessionCookie(s.ConsumeMagic(nil, s.magicPath(false, user.Email)).Cookies())
	var fresh models.User
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&fresh))
	raw, err := facades.Crypt().DecryptString(fresh.TOTPSecret)
	s.Nil(err)
	code, err := totp.GenerateCode(raw, time.Now().Add(30*time.Second))
	s.Nil(err)
	res, err := s.Http(s.T()).WithCookie(pending).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/login/2fa", strings.NewReader(url.Values{"code": {code}}.Encode()))
	s.Nil(err)
	res.AssertFound()
	s.Equal("/dashboard", res.Headers().Get("Location"))

	return s.SessionCookie(res.Cookies())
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
