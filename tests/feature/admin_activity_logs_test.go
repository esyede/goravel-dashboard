package feature

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AdminActivityLogsTestSuite struct {
	suite.Suite
	tests.TestCase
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
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	actor := uint(1)
	s.log("user", &actor, "auth.login", "user", &actor, nil, nil)
	s.log("admin", &actor, "admin.user_edited", "user", &actor, nil, nil)
	s.log("system", nil, "user.deleted", "", nil, nil, nil)

	body := s.content(s.get(cookie, "/admin/activity-logs"))
	s.Contains(body, `"action":"auth.login"`)
	s.Contains(body, `"action":"admin.user_edited"`)
	s.Contains(body, `"action":"user.deleted"`)
	s.Contains(body, `"actorType":"user"`)
	s.Contains(body, `"actorType":"admin"`)
	s.Contains(body, `"actorType":"system"`)
	s.Contains(body, `"subjectType":"user"`)
}

func (s *AdminActivityLogsTestSuite) TestFiltersCompose() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	actor := uint(7)
	teamID := uint(3)
	s.log("user", &actor, "auth.login", "", nil, nil, nil)
	s.log("admin", &actor, "admin.user_edited", "user", &actor, nil, nil)
	s.log("user", &actor, "team.create", "team", &teamID, &teamID, nil)

	// Action filter alone.
	onlyAction := s.content(s.get(cookie, "/admin/activity-logs?action=team.create"))
	s.Contains(onlyAction, `"action":"team.create"`)
	s.NotContains(onlyAction, `"action":"auth.login"`)

	// Actor type filter alone.
	onlyActor := s.content(s.get(cookie, "/admin/activity-logs?actorType=admin"))
	s.Contains(onlyActor, `"action":"admin.user_edited"`)
	s.NotContains(onlyActor, `"action":"team.create"`)

	// Composed: action + actor type + date range.
	composed := s.content(s.get(cookie, "/admin/activity-logs?action=team.create&actorType=user&from=2020-01-01&to=2100-01-01"))
	s.Contains(composed, `"action":"team.create"`)
	s.NotContains(composed, `"action":"auth.login"`)

	// Date range outside any row.
	outside := s.content(s.get(cookie, "/admin/activity-logs?from=2020-01-01&to=2020-01-02"))
	s.NotContains(outside, `"action":"auth.login"`)
	s.Contains(outside, `"total":0`)
}

func (s *AdminActivityLogsTestSuite) TestArbitraryPropertiesRenderSafely() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	actor := uint(1)
	props := map[string]any{"payload": "<script>alert(1)</script>", "quote": `he said "hi"`}
	s.log("user", &actor, "custom.event", "", nil, nil, props)

	body := s.content(s.get(cookie, "/admin/activity-logs"))
	s.Contains(body, "custom.event")
	// The JSON is carried in Inertia props (angle brackets escaped), never as raw markup.
	s.Contains(body, `\u003cscript`)
	s.NotContains(body, "<script>alert(1)</script>")
}

func (s *AdminActivityLogsTestSuite) TestPagination50PerPage() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	for i := 0; i < 60; i++ {
		s.log("system", nil, "bulk.event", "", nil, nil, nil)
	}

	first := s.content(s.get(cookie, "/admin/activity-logs"))
	s.Equal(50, strings.Count(first, `"action":"bulk.event"`))
	s.Contains(first, `"lastPage":2`)

	second := s.content(s.get(cookie, "/admin/activity-logs?page=2"))
	s.Equal(10, strings.Count(second, `"action":"bulk.event"`))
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

func (s *AdminActivityLogsTestSuite) admin(name, email string) *models.Admin {
	admin := &models.Admin{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

func (s *AdminActivityLogsTestSuite) login(email string) *http.Cookie {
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

func (s *AdminActivityLogsTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *AdminActivityLogsTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
