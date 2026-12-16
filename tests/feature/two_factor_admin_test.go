package feature

import (
	"net/http"
	"net/url"
	"regexp"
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

type TwoFactorAdminTestSuite struct {
	tests.FeatureSuite
	auth      *services.AdminAuthService
	twoFactor *services.TwoFactorService
	settings  *services.SettingsService
}

func TestTwoFactorAdminTestSuite(t *testing.T) {
	suite.Run(t, new(TwoFactorAdminTestSuite))
}

func (s *TwoFactorAdminTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAdminAuthService()
	s.twoFactor = services.NewTwoFactorService()
	s.settings = services.NewSettingsService()
	s.Empty(s.settings.Update(map[string]string{"security.two_factor_enabled": "true"}))
}

// Acceptance M12-3: with the setting on, a fresh admin must set up 2FA before
// any panel page.
func (s *TwoFactorAdminTestSuite) TestRequireAdminTwoFactorEnforcement() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	// Setting off: the panel works without 2FA.
	s.get(cookie, "/admin/dashboard").AssertOk()

	s.Empty(s.settings.Update(map[string]string{"security.require_admin_2fa": "true"}))

	// On: every panel page bounces to the setup route (I16).
	for _, path := range []string{"/admin/dashboard", "/admin/users", "/admin/settings", "/admin/logs"} {
		res := s.get(cookie, path)
		res.AssertFound()
		s.Equal("/admin/settings/two-factor", res.Headers().Get("Location"))
	}

	// Setup + logout stay reachable.
	s.get(cookie, "/admin/settings/two-factor").AssertOk()
	s.post(cookie, "/admin/logout", "").AssertFound()

	// With 2FA armed the panel opens again (through the shared challenge).
	secret := s.enable(s.adminByID("admin@saas.test"))
	cookie = s.loginWithCode("admin@saas.test", secret)
	s.get(cookie, "/admin/dashboard").AssertOk()
}

// Acceptance M12-3: the shared challenge serves admins and lands in the panel.
func (s *TwoFactorAdminTestSuite) TestAdminChallengeRedirectsToPanel() {
	admin := s.Admin("Root", "admin@saas.test")
	secret := s.enable(admin)

	raw, err := s.auth.RequestMagicLink("admin@saas.test")
	s.Nil(err)

	res := s.ConsumeMagic(nil, "/admin/login/magic/"+raw)
	res.AssertFound()
	s.Equal("/login/2fa", res.Headers().Get("Location"))

	pending := s.session(res)
	good := s.post(pending, "/login/2fa", url.Values{"code": {s.code(secret, time.Now())}}.Encode())
	good.AssertFound()
	s.Equal("/admin/dashboard", good.Headers().Get("Location"))

	// Login rotates the session id (fixation guard): the pre-login cookie is dead.
	s.get(pending, "/admin/dashboard").AssertFound()
	s.get(s.session(good), "/admin/dashboard").AssertOk()
}

// A wrong code at the shared challenge is logged against the pending admin.
func (s *TwoFactorAdminTestSuite) TestAdminWrongCodeIsLogged() {
	admin := s.Admin("Root", "admin@saas.test")
	s.enable(admin)

	raw, err := s.auth.RequestMagicLink("admin@saas.test")
	s.Nil(err)
	pending := s.session(s.ConsumeMagic(nil, "/admin/login/magic/"+raw))
	s.Equal("/login/2fa", s.post(pending, "/login/2fa", url.Values{"code": {"000000"}}.Encode()).Headers().Get("Location"))

	var failed models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "auth.2fa_failed").FirstOrFail(&failed))
	s.Equal("admin", failed.ActorType)
	s.Equal(admin.ID, *failed.ActorID)
	s.Equal("admin", failed.SubjectType)
}

// I13: maintenance must not lock 2FA admins out of the challenge step.
func (s *TwoFactorAdminTestSuite) TestMaintenanceAllowsAdminChallenge() {
	admin := s.Admin("Root", "admin@saas.test")
	secret := s.enable(admin)
	s.Empty(s.settings.Update(map[string]string{"app.maintenance": "true"}))

	raw, err := s.auth.RequestMagicLink("admin@saas.test")
	s.Nil(err)
	pending := s.session(s.ConsumeMagic(nil, "/admin/login/magic/"+raw))

	s.get(pending, "/login/2fa").AssertOk()
	good := s.post(pending, "/login/2fa", url.Values{"code": {s.code(secret, time.Now())}}.Encode())
	s.Equal("/admin/dashboard", good.Headers().Get("Location"))

	// Members still get the 503 page.
	s.get(nil, "/login/2fa").AssertStatus(503)
}

// M12-3: enable/disable log for admins too; admins get no notifications (D12).
func (s *TwoFactorAdminTestSuite) TestAdminEnableDisableLogs() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	s.post(cookie, "/admin/settings/two-factor/enable", "").AssertFound()
	secret := s.extractSecret(s.Content(s.get(cookie, "/admin/settings/two-factor")))
	s.post(cookie, "/admin/settings/two-factor/enable", url.Values{"code": {s.code(secret, time.Now().Add(-30*time.Second))}}.Encode()).AssertFound()

	var enabled models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "2fa.enabled").FirstOrFail(&enabled))
	s.Equal("admin", enabled.ActorType)

	s.post(cookie, "/admin/settings/two-factor/disable", url.Values{"code": {s.code(secret, time.Now())}}.Encode()).AssertFound()

	var disabled models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "2fa.disabled").FirstOrFail(&disabled))
	s.Equal("admin", disabled.ActorType)

	// D12: notifications are for users only.
	count, err := facades.Orm().Query().Model(&models.Notification{}).Count()
	s.Nil(err)
	s.Equal(int64(0), count)
}

func (s *TwoFactorAdminTestSuite) enable(admin *models.Admin) string {
	secret, _, err := s.twoFactor.Setup(admin, admin.Email)
	s.Nil(err)

	codes, err := s.twoFactor.Confirm(admin, s.code(secret, time.Now().Add(-30*time.Second)))
	s.Nil(err)
	s.Len(codes, 8)

	return secret
}

func (s *TwoFactorAdminTestSuite) code(secret string, at time.Time) string {
	value, err := totp.GenerateCode(secret, at)
	s.Nil(err)

	return value
}

func (s *TwoFactorAdminTestSuite) extractSecret(body string) string {
	match := regexp.MustCompile(`data-secret>([A-Z2-7]{16,})<`).FindStringSubmatch(body)
	s.Require().NotNil(match)

	return match[1]
}

func (s *TwoFactorAdminTestSuite) adminByID(email string) *models.Admin {
	var admin models.Admin
	s.Nil(facades.Orm().Query().Where("email", email).FirstOrFail(&admin))

	return &admin
}

func (s *TwoFactorAdminTestSuite) loginWithCode(email, secret string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res := s.ConsumeMagic(nil, "/admin/login/magic/"+raw)
	res.AssertFound()
	s.Equal("/login/2fa", res.Headers().Get("Location"))

	challenge := s.postWith(s.session(res), "/login/2fa", url.Values{"code": {s.code(secret, time.Now())}}.Encode())
	challenge.AssertFound()
	s.Equal("/admin/dashboard", challenge.Headers().Get("Location"))

	return s.session(challenge)
}

func (s *TwoFactorAdminTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *TwoFactorAdminTestSuite) mustGet(cookie *http.Cookie, uri string) testinghttp.Response {
	if cookie == nil {
		res, err := s.Http(s.T()).Get(uri)
		s.Nil(err)

		return res
	}

	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *TwoFactorAdminTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	return s.mustGet(cookie, uri)
}

func (s *TwoFactorAdminTestSuite) post(cookie *http.Cookie, uri, form string) testinghttp.Response {
	return s.postWith(cookie, uri, form)
}

func (s *TwoFactorAdminTestSuite) postWith(cookie *http.Cookie, uri, form string) testinghttp.Response {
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

func (s *TwoFactorAdminTestSuite) TestRequiredOperatorMFACanEnrollWithGlobalTwoFactorOff() {
	admin := s.Admin("Operator", "operator@example.com")
	s.Empty(s.settings.Update(map[string]string{"security.two_factor_enabled": "false"}))
	previous := facades.Config().GetBool("app.admin_require_mfa")
	facades.Config().Add("app.admin_require_mfa", true)
	s.T().Cleanup(func() { facades.Config().Add("app.admin_require_mfa", previous) })

	cookie := s.AdminLogin(admin.Email)
	s.Equal("/admin/settings/two-factor", s.get(cookie, "/admin/dashboard").Headers().Get("Location"))
	s.get(cookie, "/admin/settings/two-factor").AssertOk()
	s.post(cookie, "/admin/settings/two-factor/enable", "").AssertFound()
	refreshed := s.adminByID(admin.Email)
	s.NotEmpty(refreshed.TOTPSecret)
	s.post(cookie, "/admin/settings/two-factor/disable", "").AssertForbidden()
}
