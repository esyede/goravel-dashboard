package feature

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

// The display timezone (Settings › System) changes what people read: pages,
// exports. The database keeps UTC.
type DisplayTimezoneTestSuite struct {
	tests.FeatureSuite
}

func TestDisplayTimezoneTestSuite(t *testing.T) {
	suite.Run(t, new(DisplayTimezoneTestSuite))
}

func (s *DisplayTimezoneTestSuite) SetupTest() {
	s.TruncateAllTables()
}

// 2026-12-04 20:30 UTC is 2026-12-05 03:30 in Jakarta (UTC+7).
var timezoneStamp = time.Date(2026, 12, 4, 20, 30, 0, 0, time.UTC)

func (s *DisplayTimezoneTestSuite) member() *models.User {
	user := s.User("Budi", "budi@example.com")
	_, err := facades.Orm().Query().Table("users").Where("id", user.ID).
		Update("created_at", carbon.NewDateTime(carbon.New(timezoneStamp)))
	s.Require().Nil(err)

	return user
}

func (s *DisplayTimezoneTestSuite) save(zone string) {
	s.Empty(services.NewSettingsService().Update(map[string]string{"app.display_timezone": zone}))
}

func (s *DisplayTimezoneTestSuite) TestAdminSavesTheZone() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	body := s.Content(s.Get(cookie, "/admin/settings"))
	s.Contains(body, `<select id="timezone" name="timezone"`)
	s.Contains(body, `<option value="UTC" selected>UTC (UTC+00:00)</option>`)
	s.Contains(body, `<option value="Asia/Jakarta">Asia/Jakarta (UTC+07:00)</option>`)

	form := url.Values{"name": {"SaaS Starter"}, "default_locale": {"en"}, "timezone": {"Asia/Jakarta"}, "signup_enabled": {"true"}}
	s.PatchForm(cookie, "/admin/settings", form.Encode()).AssertFound()
	s.Equal("Asia/Jakarta", services.NewSettingsService().String(nil, "app.display_timezone"))
	body = s.Content(s.Get(cookie, "/admin/settings"))
	s.Contains(body, `<option value="Asia/Jakarta" selected>`)
	s.Contains(body, `data-timezone="Asia/Jakarta"`)

	// Anything outside the IANA list is refused (aliases too).
	for _, zone := range []string{"Mars/Base", "Asia/Calcutta", "Local", ""} {
		form.Set("timezone", zone)
		s.PatchForm(cookie, "/admin/settings", form.Encode()).AssertFound()
		s.Contains(s.Content(s.Get(cookie, "/admin/settings")), fieldError("timezone", "admin.settings.errors.invalid"), zone)
		s.Equal("Asia/Jakarta", services.NewSettingsService().String(nil, "app.display_timezone"), zone)
	}
}

func (s *DisplayTimezoneTestSuite) TestPagesShowTheZoneTheDatabaseKeepsUTC() {
	user := s.member()
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	s.Contains(s.Content(s.Get(cookie, "/admin/users")), "2026-12-04 20:30")

	s.save("Asia/Jakarta")
	body := s.Content(s.Get(cookie, "/admin/users"))
	s.Contains(body, "2026-12-05 03:30")
	s.NotContains(body, "2026-12-04 20:30")

	var stored models.User
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&stored))
	s.True(stored.CreatedAt.StdTime().Equal(timezoneStamp))
	s.Equal("UTC", facades.Config().GetString("app.timezone"))

	// A new row is still written in UTC.
	s.save("America/New_York")
	fresh := s.User("Citra", "citra@example.com")
	var reread models.User
	s.Nil(facades.Orm().Query().Where("id", fresh.ID).FirstOrFail(&reread))
	_, offset := reread.CreatedAt.StdTime().Zone()
	s.Zero(offset)
}

func (s *DisplayTimezoneTestSuite) TestExportsCarryTheZone() {
	s.member()
	s.save("Asia/Jakarta")

	cookie := s.MemberLogin("budi@example.com")
	var bundle struct {
		Profile map[string]any `json:"profile"`
	}
	s.Nil(json.Unmarshal([]byte(s.Content(s.Get(cookie, "/settings/export"))), &bundle))
	s.Equal("2026-12-05T03:30:00+07:00", bundle.Profile["created_at"])
	s.Regexp(`\+07:00$`, bundle.Profile["last_login_at"])

	s.Admin("Root", "admin@saas.test")
	csv := s.Content(s.Get(s.AdminLogin("admin@saas.test"), "/admin/users/export"))
	s.Contains(csv, "last_login_at (Asia/Jakarta),created_at (Asia/Jakarta)")
	s.Contains(csv, "2026-12-05 03:30")
}
