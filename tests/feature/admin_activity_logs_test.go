package feature

import (
	"encoding/json"
	"github.com/goravel/framework/support/carbon"
	"strconv"
	"strings"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AdminActivityLogsTestSuite struct {
	tests.FeatureSuite
	auth *services.AdminAuthService
}

func TestAdminActivityLogsTestSuite(t *testing.T) {
	suite.Run(t, new(AdminActivityLogsTestSuite))
}

func (s *AdminActivityLogsTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAdminAuthService()
}

func (s *AdminActivityLogsTestSuite) TestTableRendersActorsActionsSubjects() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	actor := uint(1)
	s.log("user", &actor, "auth.login", "user", &actor, nil, nil)
	s.log("admin", &actor, "admin.user_edited", "user", &actor, nil, nil)
	s.log("system", nil, "user.deleted", "", nil, nil, nil)

	body := s.Content(s.Get(cookie, "/admin/activity-logs"))
	s.Contains(body, `data-action="auth.login"`)
	s.Contains(body, `data-action="admin.user_edited"`)
	s.Contains(body, `data-action="user.deleted"`)
	s.Contains(body, `data-actor="user"`)
	s.Contains(body, `data-actor="admin"`)
	s.Contains(body, `data-actor="system"`)
	s.Contains(body, `data-subject="user"`)
}

func (s *AdminActivityLogsTestSuite) TestFiltersCompose() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	actor := uint(7)
	teamID := uint(3)
	s.log("user", &actor, "auth.login", "", nil, nil, nil)
	s.log("admin", &actor, "admin.user_edited", "user", &actor, nil, nil)
	s.log("user", &actor, "team.create", "team", &teamID, &teamID, nil)

	// Action filter alone.
	onlyAction := s.Content(s.Get(cookie, "/admin/activity-logs?action=team.create"))
	s.Contains(onlyAction, `data-action="team.create"`)
	s.NotContains(onlyAction, `data-action="auth.login"`)

	// Actor type filter alone.
	onlyActor := s.Content(s.Get(cookie, "/admin/activity-logs?actorType=admin"))
	s.Contains(onlyActor, `data-action="admin.user_edited"`)
	s.NotContains(onlyActor, `data-action="team.create"`)

	// Composed: action + actor type + date range.
	composed := s.Content(s.Get(cookie, "/admin/activity-logs?action=team.create&actorType=user&from=2020-01-01&to=2100-01-01"))
	s.Contains(composed, `data-action="team.create"`)
	s.NotContains(composed, `data-action="auth.login"`)

	// A single-day range (from = to = today) keeps today's rows on every engine.
	today := carbon.Now().ToDateString()
	sameDay := s.Content(s.Get(cookie, "/admin/activity-logs?action=team.create&from="+today+"&to="+today))
	s.Contains(sameDay, `data-action="team.create"`)

	// Date range outside any row.
	outside := s.Content(s.Get(cookie, "/admin/activity-logs?from=2020-01-01&to=2020-01-02"))
	s.NotContains(outside, `data-action="auth.login"`)
	s.Contains(outside, `data-total="0"`)
}

func (s *AdminActivityLogsTestSuite) TestArbitraryPropertiesRenderSafely() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	actor := uint(1)
	props := map[string]any{"payload": "<script>alert(1)</script>", "quote": `he said "hi"`}
	s.log("user", &actor, "custom.event", "", nil, nil, props)

	body := s.Content(s.Get(cookie, "/admin/activity-logs"))
	s.Contains(body, "custom.event")
	// Properties render HTML-escaped inside the details row, never as raw markup.
	s.Contains(body, `&lt;script&gt;alert(1)&lt;/script&gt;`)
	s.NotContains(body, "<script>alert(1)</script>")
}

// The viewer sidebar: category filter, free-text search and facet counts.
func (s *AdminActivityLogsTestSuite) TestCategorySearchAndFacets() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	actor := uint(1)
	s.log("user", &actor, "team.create", "", nil, nil, map[string]any{"name": "Zebra Squad"})
	s.log("user", &actor, "team.rename", "", nil, nil, nil)
	s.log("admin", &actor, "admin.login", "", nil, nil, nil)
	s.log("system", nil, "user.deleted", "", nil, nil, nil)

	// The admin's own login is logged too: 5 entries, 2 of them by admins.
	body := s.Content(s.Get(cookie, "/admin/activity-logs"))
	s.Contains(body, `data-facet="actor:admin" data-count="2"`)
	s.Contains(body, `data-facet="actor:system" data-count="1"`)
	s.Contains(body, `data-facet="actor:user" data-count="2"`)
	s.Contains(body, `data-facet="category:team" data-count="2"`)

	team := s.Content(s.Get(cookie, "/admin/activity-logs?category=team"))
	s.Contains(team, `data-action="team.rename"`)
	s.NotContains(team, `data-action="admin.login"`)
	// Category counts ignore the category filter itself.
	s.Contains(team, `data-facet="category:admin" data-count="2"`)

	found := s.Content(s.Get(cookie, "/admin/activity-logs?q=zebra"))
	s.Contains(found, `data-total="1"`)
	s.Contains(found, `data-action="team.create"`)

	// LIKE wildcards in the search text are literal.
	s.Contains(s.Content(s.Get(cookie, "/admin/activity-logs?q=%25")), `data-total="0"`)

	// Unknown categories are ignored rather than injected.
	s.Contains(s.Content(s.Get(cookie, "/admin/activity-logs?category=x'%20OR%201=1")), `data-total="5"`)
	s.Contains(s.Content(s.Get(cookie, "/admin/activity-logs?per_page=25")), `<option value="25" selected>`)
}

// 10 per page by default; the footer offers 10/25/50/100 and every link
// keeps the choice.
func (s *AdminActivityLogsTestSuite) TestPagination() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	for i := 0; i < 60; i++ {
		s.log("system", nil, "bulk.event", "", nil, nil, nil)
	}

	first := s.Content(s.Get(cookie, "/admin/activity-logs"))
	s.Equal(10, strings.Count(first, `data-action="bulk.event"`))
	s.Contains(first, `href="/admin/activity-logs?page=2"`)
	// The footer names the rows on the page and the total (the admin's
	// sign-in is one more entry).
	s.Contains(first, ">1–10 of 61 results")
	s.Contains(s.Content(s.Get(cookie, "/admin/activity-logs?page=2")), ">11–20 of 61 results")
	// The page size is the filter bar's first field.
	s.Regexp(`class="filter-fields"><div class="filter-size"><select id="per_page" name="per_page"`, first)

	wide := s.Content(s.Get(cookie, "/admin/activity-logs?per_page=25&page=3"))
	s.Equal(10, strings.Count(wide, `data-action="bulk.event"`))
	s.Contains(wide, `href="/admin/activity-logs?page=2&amp;per_page=25"`)
	s.Contains(wide, `<option value="25" selected>`, "the filter form keeps it")
	s.Contains(wide, ">51–61 of 61 results")

	s.Equal(50, strings.Count(s.Content(s.Get(cookie, "/admin/activity-logs?per_page=50")), `data-action="bulk.event"`))
	s.Equal(10, strings.Count(s.Content(s.Get(cookie, "/admin/activity-logs?per_page=7")), `data-action="bulk.event"`), "unknown sizes fall back")
}

// A text search without dates covers the last 30 days, shown in the date
// field; naming dates widens it.
func (s *AdminActivityLogsTestSuite) TestSearchIsBoundedToRecentDays() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	s.log("system", nil, "team.create", "", nil, nil, map[string]any{"name": "Zebra recent"})
	s.log("system", nil, "team.create", "", nil, nil, map[string]any{"name": "Zebra old"})
	var old models.ActivityLog
	s.Nil(facades.Orm().Query().Order("id desc").First(&old))
	_, err := facades.Orm().Query().Table("activity_logs").Where("id", old.ID).
		Update("created_at", carbon.NewDateTime(carbon.Now().SubDays(90)))
	s.Nil(err)

	recent := s.Content(s.Get(cookie, "/admin/activity-logs?q=zebra"))
	s.Contains(recent, `data-total="1"`)
	s.Contains(recent, `value="`+carbon.Now().SubDays(29).ToDateString()+`"`)

	wide := s.Content(s.Get(cookie, "/admin/activity-logs?q=zebra&from="+carbon.Now().SubDays(120).ToDateString()))
	s.Contains(wide, `data-total="2"`)
}

// Pages are cut over the ids first (deferred join): each page holds the
// right rows, newest first, also under a date range.
func (s *AdminActivityLogsTestSuite) TestPagesHoldTheRightRows() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")
	for i := 0; i < 15; i++ {
		s.log("system", nil, "bulk.e"+strconv.Itoa(i), "", nil, nil, nil)
	}

	for _, uri := range []string{"/admin/activity-logs?category=bulk&page=2", "/admin/activity-logs?category=bulk&page=2&from=" + carbon.Now().SubDays(1).ToDateString()} {
		second := s.Content(s.Get(cookie, uri))
		s.Contains(second, `data-total="15"`, uri)
		for i := 0; i < 15; i++ {
			if i < 5 {
				s.Contains(second, `data-action="bulk.e`+strconv.Itoa(i)+`"`, uri)
			} else {
				s.NotContains(second, `data-action="bulk.e`+strconv.Itoa(i)+`"`, uri)
			}
		}
		s.Less(strings.Index(second, `data-action="bulk.e4"`), strings.Index(second, `data-action="bulk.e0"`), "newest first")
	}
}

// log inserts an activity row directly (fixture helper, M8-2).
func (s *AdminActivityLogsTestSuite) log(actorType string, actorID *uint, action, subjectType string, subjectID, teamID *uint, props map[string]any) {
	row := models.ActivityLog{
		ActorType: actorType, ActorID: actorID,
		Action: action, SubjectType: subjectType, SubjectID: subjectID, TeamID: teamID,
	}
	if props != nil {
		encoded, err := json.Marshal(props)
		s.Nil(err)
		row.Properties = models.JSON(encoded)
	}
	s.Nil(facades.Orm().Query().Create(&row))
}

// The trail filters by team and by one member; IP and subject are columns.
func (s *AdminActivityLogsTestSuite) TestFiltersByTeamAndMember() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	ayu := &models.User{Name: "Ayu", Email: "ayu@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(ayu))
	team := &models.Team{Name: "Acme", OwnerID: ayu.ID}
	s.Nil(facades.Orm().Query().Create(team))
	other := &models.Team{Name: "Other", OwnerID: ayu.ID}
	s.Nil(facades.Orm().Query().Create(other))

	s.log("user", &ayu.ID, "project.create", "project", &team.ID, &team.ID, nil)
	s.log("user", &ayu.ID, "project.create", "project", &other.ID, &other.ID, nil)
	s.log("system", nil, "bulk.event", "", nil, &team.ID, nil)
	_, err := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", "bulk.event").Update("ip", "203.0.113.9")
	s.Nil(err)

	byTeam := s.Content(s.Get(cookie, "/admin/activity-logs?team="+strconv.FormatUint(uint64(team.ID), 10)))
	s.Contains(byTeam, `data-total="2"`)
	s.Contains(byTeam, "203.0.113.9")
	s.Contains(byTeam, "project #")

	byUser := s.Content(s.Get(cookie, "/admin/activity-logs?user="+strconv.FormatUint(uint64(ayu.ID), 10)))
	s.Contains(byUser, `data-total="2"`)
	s.Contains(byUser, "data-user-chip")
	s.Regexp(`data-user-chip[^>]*>\s*<i class="fa fa-user"></i> Ayu`, byUser)
}
