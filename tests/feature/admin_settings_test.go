package feature

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AdminSettingsTestSuite struct {
	suite.Suite
	tests.TestCase
	auth *services.AdminAuthService
}

func TestAdminSettingsTestSuite(t *testing.T) {
	suite.Run(t, new(AdminSettingsTestSuite))
}

func (s *AdminSettingsTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAdminAuthService()
}

func (s *AdminSettingsTestSuite) TestFormRendersAndSavesWithFlash() {
	cookie := s.login()

	body := s.content(s.get(cookie, "/admin/settings"))
	s.Contains(body, `id="settings-form"`)
	s.Contains(body, `name="support_email"`)

	form := url.Values{
		"name":               {"SaaS Starter"},
		"support_email":      {"help@saas.test"},
		"default_locale":     {"id"},
		"signup_enabled":     {"true"},
		"maintenance":        {"false"},
		"two_factor_enabled": {"true"},
		"require_admin_2fa":  {"true"},
	}.Encode()
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch("/admin/settings", strings.NewReader(form))
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/settings", res.Headers().Get("Location"))

	var name models.Setting
	s.Nil(facades.Orm().Query().Where("key", "app.name").FirstOrFail(&name))
	s.Equal("SaaS Starter", strings.Trim(string(name.Value), `"`))

	// require_admin_2fa is now enforced (I16): the panel bounces to the setup
	// route, which is where the flash lands.
	follow := s.content(s.get(cookie, "/admin/settings/two-factor"))
	s.Contains(follow, flashed("admin.settings.updated"))

	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "admin.settings_changed").FirstOrFail(&row))
	s.Equal("admin", row.ActorType)
}

func (s *AdminSettingsTestSuite) TestInvalidValuesFlashedAsFieldErrors() {
	cookie := s.login()

	form := url.Values{
		"name":           {"   "},
		"support_email":  {"nope"},
		"default_locale": {"fr"},
		"signup_enabled": {"maybe"},
	}.Encode()
	_, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch("/admin/settings", strings.NewReader(form))
	s.Nil(err)

	body := s.content(s.get(cookie, "/admin/settings"))
	s.Contains(body, fieldError("name", "admin.settings.errors.name_required"))
	s.Contains(body, fieldError("support_email", "admin.settings.errors.support_email_invalid"))
	s.Contains(body, fieldError("default_locale", "admin.settings.errors.default_locale_invalid"))
	s.Contains(body, fieldError("signup_enabled", "admin.settings.errors.invalid"))
}

func (s *AdminSettingsTestSuite) TestGuestsRedirected() {
	res, err := s.Http(s.T()).Get("/admin/settings")
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/login", res.Headers().Get("Location"))
}

func (s *AdminSettingsTestSuite) login() *http.Cookie {
	s.Nil(facades.Orm().Query().Create(&models.Admin{Name: "Root", Email: "admin@saas.test", Locale: "en"}))

	raw, err := s.auth.RequestMagicLink("admin@saas.test")
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *AdminSettingsTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *AdminSettingsTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}

// M9-2: the status strip reflects M9-1 toggles on the dashboard.
func (s *AdminSettingsTestSuite) TestDashboardStatusStripReflectsToggles() {
	cookie := s.login()

	body := s.content(s.get(cookie, "/admin/dashboard"))
	s.Regexp(`data-stat="maintenance">\s*Off`, body)
	s.Regexp(`data-stat="signup">\s*Open`, body)

	form := url.Values{
		"name":               {"SaaS Starter"},
		"support_email":      {""},
		"default_locale":     {"en"},
		"signup_enabled":     {"false"},
		"maintenance":        {"true"},
		"two_factor_enabled": {"false"},
		"require_admin_2fa":  {"false"},
	}.Encode()
	_, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch("/admin/settings", strings.NewReader(form))
	s.Nil(err)

	after := s.content(s.get(cookie, "/admin/dashboard"))
	s.Regexp(`data-stat="maintenance">\s*On`, after)
	s.Regexp(`data-stat="signup">\s*Closed`, after)
	s.Contains(after, "Version")
	s.Regexp(`Logs\s*<a href="/admin/logs" class="pull-right text-mono">[0-9.]+ [KM]?B</a>`, after)
}
