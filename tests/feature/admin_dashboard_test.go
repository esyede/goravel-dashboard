package feature

import (
	"fmt"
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

type AdminDashboardTestSuite struct {
	suite.Suite
	tests.TestCase
	auth *services.AdminAuthService
}

func TestAdminDashboardTestSuite(t *testing.T) {
	suite.Run(t, new(AdminDashboardTestSuite))
}

func (s *AdminDashboardTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAdminAuthService()
}

func (s *AdminDashboardTestSuite) TestStatsMatchData() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	// Controlled signups: one in the previous 30 days, two in the current window.
	old := s.userAt("Lama", "lama@example.com", -40)
	owner := s.userAt("Baru1", "baru1@example.com", -20)
	other := s.userAt("Baru2", "baru2@example.com", 0)
	suspended := s.userAt("Sena", "sena@example.com", -10)
	suspended.SuspendedAt = carbon.NewDateTime(carbon.Now())
	s.Nil(facades.Orm().Query().Save(suspended))

	teams := services.NewTeamService()
	_, err := teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	second, err := teams.CreateTeam(other, "Beta")
	s.Nil(err)
	// Beta has two members, so it tops the member ranking.
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: second.ID, UserID: old.ID, Role: services.RoleViewer}))

	// Active users: signed in within the last 30 days (owner only). Stamped
	// after CreateTeam, which saves the user model.
	s.loggedInAt(owner, -5)
	s.loggedInAt(other, -40)

	res := s.get(cookie, "/admin/dashboard")
	res.AssertOk()

	body := s.content(res)
	s.Contains(body, `data-stat="total_users">4<`)
	s.Contains(body, `data-new-users="3"`)
	s.Contains(body, `data-new-users-delta="200"`)
	s.Contains(body, `data-stat="total_teams">2<`)
	s.Contains(body, `data-stat="active_users">1<`)
	s.NotContains(body, "total_projects")
	top := body[strings.Index(body, `class="bar-list"`):]
	s.Less(strings.Index(top, ">Beta<"), strings.Index(top, ">Acme<"))
	s.Contains(top, "<b>2</b>")
	s.Regexp(`data-stat="suspended_users">\s*1\s*<`, body)
}

func (s *AdminDashboardTestSuite) TestDeltaNewWhenPreviousEmpty() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	s.userAt("Baru", "baru@example.com", -5)

	body := s.content(s.get(cookie, "/admin/dashboard"))
	s.Contains(body, `data-new-users="1"`)
	s.Contains(body, `data-new-users-delta="null"`)
}

func (s *AdminDashboardTestSuite) TestSignupChartBuckets() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	s.userAt("Kemarin1", "k1@example.com", -1)
	s.userAt("Kemarin2", "k2@example.com", -1)
	s.userAt("HariIni", "hi@example.com", 0)

	body := s.content(s.get(cookie, "/admin/dashboard"))
	// The chart's data table has one row per day of the 30-day window.
	chart := body[strings.Index(body, `id="signups-chart"`):]
	s.Equal(30, strings.Count(chart[:strings.Index(chart, "</table>")], `<td class="text-mono">`))

	today := carbon.Now().ToDateString()
	yesterday := carbon.Now().SubDays(1).ToDateString()
	s.Contains(body, fmt.Sprintf(`<td class="text-mono">%s</td><td class="text-right">1</td>`, today))
	s.Contains(body, fmt.Sprintf(`<td class="text-mono">%s</td><td class="text-right">2</td>`, yesterday))
}

func (s *AdminDashboardTestSuite) loggedInAt(user *models.User, daysAgo int) {
	stamp := carbon.Now().AddDays(daysAgo).ToDateTimeString()
	_, err := facades.Orm().Query().Table("users").Where("id = ?", user.ID).Update("last_login_at", stamp)
	s.Nil(err)
}

func (s *AdminDashboardTestSuite) userAt(name, email string, daysAgo int) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	if daysAgo != 0 {
		stamp := carbon.Now().AddDays(daysAgo).ToDateTimeString()
		_, err := facades.Orm().Query().Table("users").Where("id = ?", user.ID).Update("created_at", stamp)
		s.Nil(err)
	}

	return user
}

func (s *AdminDashboardTestSuite) admin(name, email string) *models.Admin {
	admin := &models.Admin{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

func (s *AdminDashboardTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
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

func (s *AdminDashboardTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *AdminDashboardTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
