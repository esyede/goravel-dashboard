package feature

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AdminSettingsTestSuite struct {
	tests.FeatureSuite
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

	body := s.Content(s.Get(cookie, "/admin/settings"))
	s.Contains(body, `data-settings-form="app"`)
	s.Contains(body, `name="support_email"`)
	s.Contains(body, `name="lock_timezone"`)

	form := url.Values{
		"name":               {"Goravel Dashboard"},
		"support_email":      {"help@saas.test"},
		"default_locale":     {"id"},
		"signup_enabled":     {"true"},
		"maintenance":        {"false"},
		"two_factor_enabled": {"true"},
		"require_admin_2fa":  {"true"},
		"lock_timezone":      {"true"},
	}.Encode()
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch("/admin/settings", strings.NewReader(form))
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/settings", res.Headers().Get("Location"))

	var name models.Setting
	s.Nil(facades.Orm().Query().Where("key", "app.name").FirstOrFail(&name))
	s.Equal("Goravel Dashboard", strings.Trim(string(name.Value), `"`))
	s.True(services.NewSettingsService().Bool(nil, "app.lock_timezone"))

	// require_admin_2fa is now enforced (I16): the panel bounces to the setup
	// route, which is where the flash lands.
	follow := s.Content(s.Get(cookie, "/admin/settings/two-factor"))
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

	body := s.Content(s.Get(cookie, "/admin/settings"))
	s.Contains(body, fieldError("name", "admin.settings.errors.name_required"))
	s.Contains(body, fieldError("support_email", "admin.settings.errors.support_email_invalid"))
	s.Contains(body, fieldError("default_locale", "admin.settings.errors.default_locale_invalid"))
	s.Contains(body, fieldError("signup_enabled", "admin.settings.errors.invalid"))
}

// Each card saves on its own: the switches of the other cards, absent from
// its request, keep their stored values.
func (s *AdminSettingsTestSuite) TestEachCardSavesOnlyItsOwnSettings() {
	cookie := s.login()
	settings := services.NewSettingsService()
	s.Empty(settings.Update(map[string]string{
		"app.lock_locale": "true", "login.check_mx": "true",
		"security.two_factor_enabled": "true", "security.require_admin_2fa": "false", "security.passkey_enabled": "true",
	}))
	body := s.Content(s.Get(cookie, "/admin/settings"))
	s.Contains(body, `data-settings-form="maintenance"`)
	s.Contains(body, `name="card" value="login_guard"`)

	s.PatchForm(cookie, "/admin/settings", "card=maintenance&maintenance=true").AssertFound()
	s.True(settings.Bool(nil, "app.maintenance"))
	s.True(settings.Bool(nil, "app.lock_locale"))
	s.True(settings.Bool(nil, "login.check_mx"))
	s.True(settings.Bool(nil, "security.passkey_enabled"))

	// A registry card with its switch off turns it off.
	s.PatchForm(cookie, "/admin/settings", "card=login_guard&login__min_fill_seconds=2").AssertFound()
	s.False(settings.Bool(nil, "login.check_mx"))
	s.True(settings.Bool(nil, "app.maintenance"))
	s.True(settings.Bool(nil, "app.lock_locale"))
}

// The Access card sets how many teams one member may start.
func (s *AdminSettingsTestSuite) TestAccessCardSetsTeamsPerMember() {
	cookie := s.login()
	body := s.Content(s.Get(cookie, "/admin/settings"))
	s.Contains(body, `data-card="teams"`)
	s.Contains(body, `name="limits__teams_per_user" value="1"`)

	s.PatchForm(cookie, "/admin/settings", "name=Goravel+Dashboard&default_locale=en&limits__teams_per_user=3").AssertFound()
	s.Equal(3, services.NewSettingsService().Int(nil, "limits.teams_per_user"))

	s.PatchForm(cookie, "/admin/settings", "name=Goravel+Dashboard&default_locale=en&limits__teams_per_user=0")
	s.Equal(3, services.NewSettingsService().Int(nil, "limits.teams_per_user"))
}

func (s *AdminSettingsTestSuite) TestGuestsRedirected() {
	res, err := s.Http(s.T()).Get("/admin/settings")
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/login", res.Headers().Get("Location"))
}

func (s *AdminSettingsTestSuite) login() *http.Cookie {
	s.Admin("Root", "admin@saas.test")

	raw, err := s.auth.RequestMagicLink("admin@saas.test")
	s.Nil(err)

	res, err := s.Http(s.T()).Post("/admin/login/magic/"+raw, nil)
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

// M9-2: the status strip reflects M9-1 toggles on the dashboard.
func (s *AdminSettingsTestSuite) TestDashboardStatusStripReflectsToggles() {
	cookie := s.login()

	body := s.Content(s.Get(cookie, "/admin/dashboard"))
	s.Regexp(`data-stat="maintenance">\s*Off`, body)
	s.Regexp(`data-stat="signup">\s*Open`, body)

	form := url.Values{
		"name":               {"Goravel Dashboard"},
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

	after := s.Content(s.Get(cookie, "/admin/dashboard"))
	s.Regexp(`data-stat="maintenance">\s*On`, after)
	s.Regexp(`data-stat="signup">\s*Closed`, after)
	s.Contains(after, "Version")
	s.Regexp(`Logs\s*<a href="/admin/logs" class="pull-right text-mono">[0-9.]+ [KM]?B</a>`, after)
}

func (s *AdminSettingsTestSuite) TestPublicPagesCanBeEditedAndFAQHidden() {
	const faq = "/admin/public-pages/faq-en"
	const terms = "/admin/public-pages/terms-en"
	s.Get(nil, faq).AssertFound()

	cookie := s.login()
	editor := s.Get(cookie, faq)
	editor.AssertOk()
	s.Contains(s.Content(editor), "How do I sign in?")
	invalid := s.PostForm(cookie, faq, url.Values{"content": {"[]"}}.Encode())
	invalid.AssertStatus(http.StatusUnprocessableEntity)

	res := s.PostForm(cookie, faq, url.Values{"content": {`[{"question":"Can I edit the FAQ?","answer":"Updated answer."}]`}}.Encode())
	res.AssertFound()
	s.Contains(s.Content(s.Get(nil, "/faq")), "Updated answer.")
	s.Contains(s.Content(s.Get(nil, "/")), "Can I edit the FAQ?")

	res = s.PostForm(cookie, terms, url.Values{"content": {"<script>blocked-script</script><h2>Updated terms</h2><p>New content.</p>"}}.Encode())
	res.AssertFound()
	legal := s.Content(s.Get(nil, "/terms"))
	s.Contains(legal, "<h2>Updated terms</h2>")
	s.NotContains(legal, "blocked-script")
	res, err := s.Http(s.T()).Get("/locale/id")
	s.NoError(err)
	for _, localized := range res.Cookies() {
		if localized.Name == facades.Config().GetString("session.cookie") {
			s.Contains(s.Content(s.Get(localized, "/faq")), "Pertanyaan umum")
			s.NotContains(s.Content(s.Get(localized, "/terms")), "Updated terms")
		}
	}

	toggle, err := s.Http(s.T()).WithCookie(cookie).WithHeader("HX-Request", "true").
		WithHeader("Content-Type", "application/x-www-form-urlencoded").Post(faq, strings.NewReader("visible=false"))
	s.Require().NoError(err)
	toggle.AssertOk()
	s.Contains(s.Content(toggle), `data-faq-visible="false"`)
	s.NotContains(s.Content(toggle), "public-page-editor")
	s.Get(nil, "/faq").AssertNotFound()
	s.NotContains(s.Content(s.Get(nil, "/")), `href="/faq"`)
	s.Contains(s.Content(s.Get(nil, "/terms")), "Updated terms")
	s.PostForm(cookie, faq, url.Values{"visible": {"true"}}.Encode()).AssertFound()
	s.Contains(s.Content(s.Get(nil, "/faq")), "Updated answer.")
}
