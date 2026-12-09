package feature

import (
	"net/http"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type SettingsEnforcementTestSuite struct {
	tests.FeatureSuite
	auth     *services.AuthService
	settings *services.SettingsService
}

func TestSettingsEnforcementTestSuite(t *testing.T) {
	suite.Run(t, new(SettingsEnforcementTestSuite))
}

func (s *SettingsEnforcementTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.settings = services.NewSettingsService()
}

func (s *SettingsEnforcementTestSuite) set(key, value string) {
	s.Empty(s.settings.Update(map[string]string{key: value}))
}

// Signup toggle: blocked for new emails, unaffected for existing users (M9-1).
func (s *SettingsEnforcementTestSuite) TestSignupDisabledBlocksNewButNotExisting() {
	existing := s.User("Budi", "budi@example.com")

	s.set("auth.signup_enabled", "false")

	// New email: a signup link mailed before signups closed is refused.
	raw, err := s.auth.RequestSignupLink("baru@example.com", "Baru")
	s.Nil(err)
	res, err := s.Http(s.T()).Post("/login/magic/"+raw, nil)
	s.Nil(err)
	res.AssertFound()
	body := s.Content(s.Get(s.session(res), "/login"))
	s.Contains(body, alerted("danger", "auth.signup_disabled"))

	count, err := facades.Orm().Query().Model(&models.User{}).Where("email", "baru@example.com").Count()
	s.Nil(err)
	s.Equal(int64(0), count)

	// Existing user still logs in.
	raw2, err := s.auth.RequestMagicLink(existing.Email)
	s.Nil(err)
	login, err := s.Http(s.T()).Post("/login/magic/"+raw2, nil)
	s.Nil(err)
	login.AssertFound()
	s.Equal("/dashboard", login.Headers().Get("Location"))
}

// Maintenance toggle: 503 to members, admin panel unaffected (M9-1, I13).
func (s *SettingsEnforcementTestSuite) TestMaintenanceModeBlocksMembersOnly() {
	s.Admin("Root", "admin@saas.test")
	adminRaw, _ := services.NewAdminAuthService().RequestMagicLink("admin@saas.test")
	adminLogin, err := s.Http(s.T()).Post("/admin/login/magic/"+adminRaw, nil)
	s.Nil(err)
	adminCookie := s.session(adminLogin)

	s.User("Budi", "budi@example.com")
	memberCookie := s.MemberLogin("budi@example.com")

	s.set("app.maintenance", "true")

	// Member routes answer 503.
	for _, path := range []string{"/dashboard", "/settings/profile"} {
		res := s.Get(memberCookie, path)
		res.AssertStatus(503)
	}

	// Admin panel keeps working (I13).
	s.Get(adminCookie, "/admin/dashboard").AssertOk()
	s.Get(adminCookie, "/admin/users").AssertOk()

	// Off again → members pass.
	s.set("app.maintenance", "false")
	s.Get(memberCookie, "/settings/profile").AssertOk()
}

// app.default_locale drives locale resolution when nothing else applies (§4.5).
func (s *SettingsEnforcementTestSuite) TestDefaultLocaleUsedForGuests() {
	s.set("app.default_locale", "id")

	body := s.Content(s.Get(nil, "/login"))
	s.Contains(body, `<html lang="id" `)
}

// app.name lands in the shared props used by layouts (M9-1).
func (s *SettingsEnforcementTestSuite) TestAppNameInSharedProps() {
	s.set("app.name", "Nama Baru")

	body := s.Content(s.Get(nil, "/login"))
	s.Contains(body, "<b>Nama Baru</b>")
}

func (s *SettingsEnforcementTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}
