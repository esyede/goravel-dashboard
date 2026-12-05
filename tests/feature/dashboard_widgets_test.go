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
	appsupport "goravel/app/support"
	"goravel/tests"
)

type DashboardWidgetsTestSuite struct {
	tests.FeatureSuite
	auth  *services.AuthService
	teams *services.TeamService
}

func TestDashboardWidgetsTestSuite(t *testing.T) {
	suite.Run(t, new(DashboardWidgetsTestSuite))
}

func (s *DashboardWidgetsTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.teams = services.NewTeamService()
}

// TestAdminDashboardShowsRecentSignupsAndActivity covers M8-4 admin widgets.
func (s *DashboardWidgetsTestSuite) TestAdminDashboardShowsRecentSignupsAndActivity() {
	s.Admin("Root", "admin@saas.test")

	s.User("Budi", "budi@example.com")
	s.User("Citra", "citra@example.com")

	raw, err := services.NewAdminAuthService().RequestMagicLink("admin@saas.test")
	s.Nil(err)
	login, err := s.Http(s.T()).Post("/admin/login/magic/"+raw, nil)
	s.Nil(err)
	cookie := s.session(login)

	// Login creates the row the activity widget shows.
	body := s.Content(s.Get(cookie, "/admin/dashboard"))
	s.Contains(body, `href="/admin/users/`)
	s.Contains(body, "budi@example.com")
	s.Contains(body, "citra@example.com")
	s.Contains(body, `data-action="admin.login"`)

	// The activity box is a plain table, no timeline: 8 rows, the height of
	// the 5 signups beside it, sharing out the box.
	for i := 0; i < 12; i++ {
		s.log("team.create", 1)
	}
	body = s.Content(s.Get(cookie, "/admin/dashboard"))
	s.Equal(8, strings.Count(body, `<tr data-action=`))
	s.Contains(body, `class="box box-fill"`)
	s.NotContains(body, `class="timeline"`)
	s.NotContains(body, `title="team.create"`)
}

// TestTeamFeedShowsOnlyCurrentTeamRows covers M8-4 team activity feed.
func (s *DashboardWidgetsTestSuite) TestTeamFeedShowsOnlyCurrentTeamRows() {
	owner := s.User("Ayu", "ayu@example.com")
	first, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	second, err := s.teams.CreateTeam(s.User("Budi", "budi@example.com"), "Side")
	s.Nil(err)

	// One row per team; the feed must only surface its own team's row.
	s.log("team.create", first.ID)
	s.log("team.create", second.ID)

	cookie := s.MemberLogin(owner.Email)
	body := s.Content(s.Get(cookie, fmt.Sprintf("/teams/%d/dashboard", first.ID)))

	// 2 team.create rows exist; only 1 lands in this team's feed.
	s.Equal(1, strings.Count(body, `data-action="team.create"`))
}

// The team dashboard lists as many activity rows as fit beside the members
// (and the setup checklist), and at most 5 members.
func (s *DashboardWidgetsTestSuite) TestTeamActivityFitsBesideTheMembers() {
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	for i := 0; i < 20; i++ {
		s.log("team.create", team.ID)
	}
	cookie := s.MemberLogin(owner.Email)
	page := fmt.Sprintf("/teams/%d/dashboard", team.ID)

	// One member (63px) and the checklist (two steps, 192px): 6 rows of 37px.
	body := s.Content(s.Get(cookie, page))
	s.Contains(body, `class="plain-list checklist"`)
	s.Equal(6, strings.Count(body, `<tr data-action=`))
	s.Contains(body, `class="box box-fill"`)

	// Seven members, five shown, no checklist: 315px, 8 rows.
	for i := 0; i < 6; i++ {
		member := s.User("", fmt.Sprintf("m%d@example.com", i))
		s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: team.ID, UserID: member.ID, Role: services.RoleViewer}))
	}
	// Members count as invited; a later updated_at marks the team renamed.
	_, err = facades.Orm().Query().Model(&models.Team{}).Where("id", team.ID).Update("updated_at", carbon.NewDateTime(carbon.Now().AddHour()))
	s.Nil(err)
	body = s.Content(s.Get(cookie, page))
	s.NotContains(body, `class="plain-list checklist"`)
	s.Equal(5, strings.Count(body, `<div class="product-img"><span class="avatar bg-primary">`))
	s.Equal(8, strings.Count(body, `<tr data-action=`))
}

// Daily buckets follow the display timezone on every engine: a row at
// 00:30 local time is today's, though it is stored as 17:30 UTC yesterday.
func (s *DashboardWidgetsTestSuite) TestDailyCountsUseAppTimezone() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"app.display_timezone": "Asia/Jakarta"}))
	today := appsupport.InZone(appsupport.AppZone(), nil).StartOfDay()
	carbon.SetTestNow(today.Copy().AddHours(10))
	defer carbon.ClearTestNow()

	for email, at := range map[string]*carbon.Carbon{
		"early@example.com": today.Copy().AddMinutes(30),
		"late@example.com":  today.Copy().SubMinutes(30),
	} {
		user := s.User("", email)
		// Stored in UTC, as the app writes every time.
		_, err := facades.Orm().Query().Model(&models.User{}).Where("id", user.ID).Update("created_at", appsupport.StoredTime(at))
		s.Nil(err)
	}

	counts := appsupport.DailyCounts(appsupport.AppZone(), "users", "created_at", "", 3)
	s.Equal([]appsupport.DayCount{
		{Day: today.Copy().SubDays(2).ToDateString(), Count: 0},
		{Day: today.Copy().SubDays(1).ToDateString(), Count: 1},
		{Day: today.ToDateString(), Count: 1},
	}, counts)
}

// Closed days are counted once a day; today stays live.
func (s *DashboardWidgetsTestSuite) TestClosedDaysAreCachedTodayIsLive() {
	dated := func(email string, at *carbon.Carbon) {
		user := s.User("", email)
		_, err := facades.Orm().Query().Model(&models.User{}).Where("id", user.ID).Update("created_at", carbon.NewDateTime(at))
		s.Nil(err)
	}
	yesterday := carbon.Now().SubDay()
	dated("one@example.com", yesterday)
	s.Equal(int64(1), appsupport.DailyCounts(appsupport.AppZone(), "users", "created_at", "", 7)[5].Count)

	dated("late@example.com", yesterday)
	s.User("", "now@example.com")
	counts := appsupport.DailyCounts(appsupport.AppZone(), "users", "created_at", "", 7)
	s.Equal(int64(1), counts[5].Count, "yesterday is cached until midnight")
	s.Equal(int64(1), counts[6].Count, "today is counted live")

	// Another series (other filter) has its own entry.
	s.Equal(int64(2), appsupport.DailyCounts(appsupport.AppZone(), "users", "created_at", "email LIKE ?", 7, "%e%")[5].Count)
}

func (s *DashboardWidgetsTestSuite) log(action string, teamID uint) {
	id := teamID
	s.Nil(facades.Orm().Query().Create(&models.ActivityLog{
		ActorType: "user", ActorID: &id,
		Action: action, SubjectType: "team", SubjectID: &id, TeamID: &id,
	}))
}

func (s *DashboardWidgetsTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}
