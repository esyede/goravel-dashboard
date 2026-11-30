package feature

import (
	"net/http"
	"strings"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type SettingsEnforcementTestSuite struct {
	suite.Suite
	tests.TestCase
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
	existing := s.user("Budi", "budi@example.com")

	s.set("auth.signup_enabled", "false")

	// New email: magic link consumed → signup refused with lang message.
	raw, err := s.auth.RequestMagicLink("baru@example.com")
	s.Nil(err)
	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()
	body := s.content(s.get(s.session(res), "/login"))
	s.Contains(body, alerted("danger", "auth.signup_disabled"))

	count, err := facades.Orm().Query().Model(&models.User{}).Where("email", "baru@example.com").Count()
	s.Nil(err)
	s.Equal(int64(0), count)

	// Existing user still logs in.
	raw2, err := s.auth.RequestMagicLink(existing.Email)
	s.Nil(err)
	login, err := s.Http(s.T()).Get("/login/magic/" + raw2)
	s.Nil(err)
	login.AssertFound()
	s.Equal("/dashboard", login.Headers().Get("Location"))
}

// Maintenance toggle: 503 to members, admin panel unaffected (M9-1, I13).
func (s *SettingsEnforcementTestSuite) TestMaintenanceModeBlocksMembersOnly() {
	s.admin("Root", "admin@saas.test")
	adminRaw, _ := services.NewAdminAuthService().RequestMagicLink("admin@saas.test")
	adminLogin, err := s.Http(s.T()).Get("/admin/login/magic/" + adminRaw)
	s.Nil(err)
	adminCookie := s.session(adminLogin)

	s.user("Budi", "budi@example.com")
	memberCookie := s.login("budi@example.com")

	s.set("app.maintenance", "true")

	// Member routes answer 503.
	for _, path := range []string{"/dashboard", "/settings/profile"} {
		res := s.get(memberCookie, path)
		res.AssertStatus(503)
	}

	// Admin panel keeps working (I13).
	s.get(adminCookie, "/admin/dashboard").AssertOk()
	s.get(adminCookie, "/admin/users").AssertOk()

	// Off again → members pass.
	s.set("app.maintenance", "false")
	s.get(memberCookie, "/settings/profile").AssertOk()
}

// app.default_locale drives locale resolution when nothing else applies (§4.5).
func (s *SettingsEnforcementTestSuite) TestDefaultLocaleUsedForGuests() {
	s.set("app.default_locale", "id")

	body := s.content(s.get(nil, "/login"))
	s.Contains(body, `<html lang="id">`)
}

// app.name lands in the shared props used by layouts (M9-1).
func (s *SettingsEnforcementTestSuite) TestAppNameInSharedProps() {
	s.set("app.name", "Nama Baru")

	body := s.content(s.get(nil, "/login"))
	s.Contains(body, "<b>Nama Baru</b>")
}

func (s *SettingsEnforcementTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *SettingsEnforcementTestSuite) admin(name, email string) *models.Admin {
	admin := &models.Admin{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

func (s *SettingsEnforcementTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.session(res)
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

func (s *SettingsEnforcementTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	if cookie == nil {
		res, err := s.Http(s.T()).Get(uri)
		s.Nil(err)

		return res
	}

	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *SettingsEnforcementTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
