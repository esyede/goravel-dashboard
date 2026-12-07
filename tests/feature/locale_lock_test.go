package feature

import (
	"net/url"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type LocaleLockTestSuite struct {
	tests.FeatureSuite
}

func TestLocaleLockTestSuite(t *testing.T) {
	suite.Run(t, new(LocaleLockTestSuite))
}

func (s *LocaleLockTestSuite) SetupTest() {
	s.TruncateAllTables()
}

func (s *LocaleLockTestSuite) lock(locale string, on bool) {
	s.Empty(services.NewSettingsService().Update(map[string]string{
		"app.default_locale": locale,
		"app.lock_locale":    map[bool]string{true: "true", false: "false"}[on],
	}))
}

func (s *LocaleLockTestSuite) storedLocale(email string) string {
	var user models.User
	s.Nil(facades.Orm().Query().Where("email", email).First(&user))

	return user.Locale
}

// Unlocked, the switchers show and a member's choice wins over the default.
func (s *LocaleLockTestSuite) TestUnlocked() {
	s.lock("id", false)
	s.Contains(s.Content(s.Get(nil, "/login")), `href="/locale/en"`)

	s.User("Ayu", "ayu@example.com")
	cookie := s.MemberLogin("ayu@example.com")
	page := s.Content(s.Get(cookie, "/settings/profile"))
	s.Contains(page, `<html lang="en"`)
	s.Contains(page, `href="/locale/id"`)
	s.Contains(page, `<select`)
}

// Locked, every page is in the default language, the switchers are gone,
// switching does nothing and the member's own choice is kept for later.
func (s *LocaleLockTestSuite) TestLocked() {
	s.lock("id", true)

	login := s.Content(s.Get(nil, "/login"))
	s.Contains(login, `<html lang="id"`)
	s.NotContains(login, `href="/locale/`)

	s.User("Ayu", "ayu@example.com")
	s.Equal("en", s.storedLocale("ayu@example.com"))
	cookie := s.MemberLogin("ayu@example.com")

	page := s.Content(s.Get(cookie, "/settings/profile"))
	s.Contains(page, `<html lang="id"`)
	s.NotContains(page, `href="/locale/`)
	s.Contains(page, `<input type="hidden" name="locale" value="en"`)

	s.Get(cookie, "/locale/en").AssertFound()
	s.Contains(s.Content(s.Get(cookie, "/settings/profile")), `<html lang="id"`)

	// Saving the profile keeps the stored choice.
	s.PatchForm(cookie, "/settings/profile", url.Values{"name": {"Ayu S"}, "locale": {"en"}}.Encode())
	s.Equal("en", s.storedLocale("ayu@example.com"))

	// Lifted, the member's choice is back.
	s.lock("id", false)
	s.Contains(s.Content(s.Get(cookie, "/settings/profile")), `<html lang="en"`)
}

// Locked, every mail is in the default language too.
func (s *LocaleLockTestSuite) TestMailsFollowTheLock() {
	mail := services.NewMailService()
	subject, _, err := mail.Render("auth.magic_link", "en", map[string]string{"app": "SaaS", "link": "x"})
	s.Nil(err)
	s.Equal("Your login link for SaaS", subject)

	s.lock("id", true)
	subject, _, err = mail.Render("auth.magic_link", "en", map[string]string{"app": "SaaS", "link": "x"})
	s.Nil(err)
	s.Equal("Tautan masuk Anda untuk SaaS", subject)
}

// The switch on Settings › System › Application saves and clears.
func (s *LocaleLockTestSuite) TestAdminToggle() {
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")
	s.Contains(s.Content(s.Get(admin, "/admin/settings")), `name="lock_locale"`)

	form := url.Values{"name": {"SaaS"}, "default_locale": {"id"}, "lock_locale": {"true"}, "signup_enabled": {"true"}}
	s.PatchForm(admin, "/admin/settings", form.Encode()).AssertFound()
	locale, locked := services.LockedLocale(nil)
	s.True(locked)
	s.Equal("id", locale)
	// The admin panel follows the lock as well.
	s.Contains(s.Content(s.Get(admin, "/admin/settings")), `<html lang="id"`)

	form.Del("lock_locale")
	s.PatchForm(admin, "/admin/settings", form.Encode()).AssertFound()
	_, locked = services.LockedLocale(nil)
	s.False(locked)
}
