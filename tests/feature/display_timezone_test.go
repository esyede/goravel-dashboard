package feature

import (
	"encoding/json"
	"net/url"
	"strconv"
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

func (s *DisplayTimezoneTestSuite) member2() *models.User {
	return s.User("Ayu", "ayu@example.com")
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

	form := url.Values{"name": {"Goravel Dashboard"}, "default_locale": {"en"}, "timezone": {"Asia/Jakarta"}, "signup_enabled": {"true"}}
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
	s.NotContains(body, ">2026-12-04 20:30<")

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

// A member picks their own zone in the profile; their pages, mails and
// export follow it, while admins keep seeing the app's.
func (s *DisplayTimezoneTestSuite) TestMemberPicksTheirOwnZone() {
	user := s.member()
	s.save("Asia/Jakarta")
	cookie := s.MemberLogin("budi@example.com")

	body := s.Content(s.Get(cookie, "/settings/profile"))
	s.Contains(body, `<option value="" selected>Same as the app: Asia/Jakarta (UTC+07:00)</option>`)
	s.Contains(body, `data-timezone="Asia/Jakarta"`)

	form := url.Values{"name": {"Budi"}, "locale": {"en"}, "timezone": {"Asia/Jayapura"}}
	s.PatchForm(cookie, "/settings/profile", form.Encode()).AssertFound()
	var stored models.User
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&stored))
	s.Equal("Asia/Jayapura", stored.Timezone)

	body = s.Content(s.Get(cookie, "/settings/profile"))
	s.Contains(body, `<option value="Asia/Jayapura" selected>`)
	s.Contains(body, `data-timezone="Asia/Jayapura"`)
	s.Contains(body, `<a href="/settings/profile" class="text-muted footer-zone"`)
	s.Contains(body, "Asia/Jayapura (UTC+09:00)")

	var bundle struct {
		Profile map[string]any `json:"profile"`
	}
	s.Nil(json.Unmarshal([]byte(s.Content(s.Get(cookie, "/settings/export"))), &bundle))
	s.Equal("2026-12-05T05:30:00+09:00", bundle.Profile["created_at"])
	s.Equal("Asia/Jayapura", bundle.Profile["timezone"])

	// The admin panel stays on the app's zone, and names the member's.
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")
	s.Contains(s.Content(s.Get(admin, "/admin/users")), "2026-12-05 03:30")
	detail := s.Content(s.Get(admin, "/admin/users/"+strconv.Itoa(int(user.ID))))
	s.Contains(detail, `<span class="pull-right text-mono">Asia/Jayapura</span>`)

	// Unknown names are refused; empty follows the app again; a form
	// without the field keeps the stored zone.
	form.Set("timezone", "Asia/Calcutta")
	s.PatchForm(cookie, "/settings/profile", form.Encode()).AssertFound()
	s.Contains(s.Content(s.Get(cookie, "/settings/profile")), fieldError("timezone", "settings.profile.timezone_invalid"))
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&stored))
	s.Equal("Asia/Jayapura", stored.Timezone)

	form.Del("timezone")
	s.PatchForm(cookie, "/settings/profile", form.Encode()).AssertFound()
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&stored))
	s.Equal("Asia/Jayapura", stored.Timezone)

	form.Set("timezone", "")
	s.PatchForm(cookie, "/settings/profile", form.Encode()).AssertFound()
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&stored))
	s.Empty(stored.Timezone)
	s.Contains(s.Content(s.Get(cookie, "/settings/profile")), `data-timezone="Asia/Jakarta"`)
}

// A locked zone wins over the member's own: their pages read the app's,
// the profile shows it without a choice, and their own is kept for when
// the lock is lifted.
func (s *DisplayTimezoneTestSuite) TestALockedTimezoneWinsOverTheMembersOwn() {
	user := s.member()
	_, err := facades.Orm().Query().Table("users").Where("id", user.ID).Update("timezone", "Asia/Jakarta")
	s.Require().Nil(err)
	s.Empty(services.NewSettingsService().Update(map[string]string{"app.display_timezone": "Asia/Tokyo", "app.lock_timezone": "true"}))
	cookie := s.MemberLogin("budi@example.com")

	body := s.Content(s.Get(cookie, "/settings/profile"))
	s.Contains(body, `data-timezone="Asia/Tokyo"`)
	s.Contains(body, "data-timezone-locked")
	s.NotContains(body, `x-data="zoneField"`)
	s.Contains(body, `<span class="text-muted footer-zone" title="Your administrator shows every time in this zone.">`)
	s.NotContains(body, `<a href="/settings/profile" class="text-muted footer-zone"`)

	form := url.Values{"name": {"Budi"}, "locale": {"en"}, "timezone": {"Europe/London"}}
	s.PatchForm(cookie, "/settings/profile", form.Encode()).AssertFound()
	var stored models.User
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&stored))
	s.Equal("Asia/Jakarta", stored.Timezone)

	s.Empty(services.NewSettingsService().Update(map[string]string{"app.lock_timezone": "false"}))
	body = s.Content(s.Get(cookie, "/settings/profile"))
	s.Contains(body, `data-timezone="Asia/Jakarta"`)
	s.Contains(body, `x-data="zoneField"`)
}

// Every date on a page carries its instant; in the admin panel also its UTC
// time as a tooltip while the zone is not UTC (members see the time alone).
// The footer names the zone.
func (s *DisplayTimezoneTestSuite) TestDatesCarryTheirUTCTime() {
	s.member()
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	body := s.Content(s.Get(cookie, "/admin/users"))
	s.Contains(body, `<time datetime="2026-12-04T20:30:00Z">2026-12-04 20:30</time>`)
	s.Contains(body, `<a href="/admin/settings" class="text-muted footer-zone"`)
	s.Contains(body, "UTC (UTC+00:00)")

	s.save("Asia/Jakarta")
	body = s.Content(s.Get(cookie, "/admin/users"))
	s.Contains(body, `<time datetime="2026-12-04T20:30:00Z" title="2026-12-04 20:30 UTC">2026-12-05 03:30</time>`)
	s.Contains(body, "Asia/Jakarta (UTC+07:00)")
	s.Contains(body, `<span class="daterange-zone">`)

	owner := s.member2()
	team, err := services.NewTeamService().CreateTeam(owner, "Acme")
	s.Nil(err)
	s.Nil(facades.Orm().Query().Create(&models.ActivityLog{ActorType: "user", ActorID: &owner.ID, Action: "team.create", TeamID: &team.ID}))
	member := s.MemberLogin("ayu@example.com")
	dashboard := s.Content(s.Get(member, "/teams/"+strconv.Itoa(int(team.ID))+"/dashboard"))
	s.Contains(dashboard, `<time datetime="`)
	s.NotContains(dashboard, ` UTC">`)
}
