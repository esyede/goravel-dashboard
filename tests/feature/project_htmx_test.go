package feature

import (
	"fmt"
	"net/http"
	"net/url"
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

// Go-only UI prototype (templ + htmx): same rules as the Inertia module.
type ProjectHtmxTestSuite struct {
	suite.Suite
	tests.TestCase
}

func TestProjectHtmxTestSuite(t *testing.T) {
	suite.Run(t, new(ProjectHtmxTestSuite))
}

func (s *ProjectHtmxTestSuite) SetupTest() {
	s.TruncateAllTables()
}

func (s *ProjectHtmxTestSuite) TestCRUDOverHtmx() {
	owner := s.user("ayu@example.com")
	team, err := services.NewTeamService().CreateTeam(owner, "Acme")
	s.Nil(err)
	cookie := s.login("ayu@example.com")
	base := fmt.Sprintf("/htmx/teams/%d/projects", team.ID)

	// Server-rendered HTML, no Inertia payload.
	index := s.request(cookie, "GET", base, "", false)
	index.AssertOk()
	body := s.content(index)
	s.Contains(body, "<!doctype html>")
	s.Contains(body, "No projects yet")
	s.NotContains(body, "data-page")

	// Validation error: 422 with only the form fragment, values kept.
	invalid := s.request(cookie, "POST", base+"/create", s.form("", "Keep me"), true)
	invalid.AssertStatus(http.StatusUnprocessableEntity)
	fragment := s.content(invalid)
	s.True(strings.HasPrefix(strings.TrimSpace(fragment), `<form id="project-form"`))
	s.Contains(fragment, "Keep me")
	s.Contains(fragment, `aria-invalid`)

	// Create: htmx follows HX-Location, the flash shows on the next page.
	created := s.request(cookie, "POST", base+"/create", s.form("Website", "Marketing site"), true)
	created.AssertOk()
	s.Equal(base, created.Headers().Get("HX-Location"))

	var project models.Project
	s.Nil(facades.Orm().Query().Where("team_id", team.ID).FirstOrFail(&project))
	s.Equal("Website", project.Name)

	body = s.content(s.request(cookie, "GET", base, "", false))
	s.Contains(body, "Project created.")
	s.Contains(body, "Website")
	s.Contains(body, "1 project")

	// Update.
	projectURL := fmt.Sprintf("%s/%d", base, project.ID)
	updated := s.request(cookie, "PATCH", projectURL, s.form("Website v2", "Rewritten"), true)
	updated.AssertOk()
	s.Equal(projectURL, updated.Headers().Get("HX-Location"))
	s.Contains(s.content(s.request(cookie, "GET", projectURL, "", false)), "Website v2")

	// Delete.
	deleted := s.request(cookie, "DELETE", projectURL, "", true)
	deleted.AssertOk()
	s.Equal(base, deleted.Headers().Get("HX-Location"))
	count, err := facades.Orm().Query().Model(&models.Project{}).Where("team_id", team.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), count)
}

// Cross-team ids answer 404 (D6); viewers read but cannot write (§5).
func (s *ProjectHtmxTestSuite) TestIsolationAndPermissions() {
	owner := s.user("ayu@example.com")
	team, err := services.NewTeamService().CreateTeam(owner, "Acme")
	s.Nil(err)
	project, err := services.NewProjectService().Create(owner, team, "Website", "")
	s.Nil(err)

	other := s.user("citra@example.com")
	otherTeam, err := services.NewTeamService().CreateTeam(other, "Globex")
	s.Nil(err)
	otherCookie := s.login("citra@example.com")
	s.request(otherCookie, "GET", fmt.Sprintf("/htmx/teams/%d/projects/%d", otherTeam.ID, project.ID), "", false).
		AssertNotFound()

	viewer := s.user("budi@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: team.ID, UserID: viewer.ID, Role: services.RoleViewer}))
	cookie := s.login("budi@example.com")
	base := fmt.Sprintf("/htmx/teams/%d/projects", team.ID)

	body := s.content(s.request(cookie, "GET", base, "", false))
	s.Contains(body, "Website")
	s.NotContains(body, "New project")

	res := s.request(cookie, "DELETE", fmt.Sprintf("%s/%d", base, project.ID), "", true)
	s.Equal(base, res.Headers().Get("HX-Location"))
	count, err := facades.Orm().Query().Model(&models.Project{}).Where("id", project.ID).Count()
	s.Nil(err)
	s.Equal(int64(1), count)
}

func (s *ProjectHtmxTestSuite) request(cookie *http.Cookie, method, uri, body string, htmx bool) testinghttp.Response {
	req := s.Http(s.T()).WithCookie(cookie).WithHeader("Content-Type", "application/x-www-form-urlencoded")
	if htmx {
		req = req.WithHeader("HX-Request", "true")
	}

	var (
		res testinghttp.Response
		err error
	)
	switch method {
	case "GET":
		res, err = req.Get(uri)
	case "POST":
		res, err = req.Post(uri, strings.NewReader(body))
	case "PATCH":
		res, err = req.Patch(uri, strings.NewReader(body))
	case "DELETE":
		res, err = req.Delete(uri, strings.NewReader(body))
	}
	s.Nil(err)

	return res
}

func (s *ProjectHtmxTestSuite) form(name, description string) string {
	return url.Values{"name": {name}, "description": {description}}.Encode()
}

func (s *ProjectHtmxTestSuite) login(email string) *http.Cookie {
	raw, err := services.NewAuthService().RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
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

func (s *ProjectHtmxTestSuite) user(email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: strings.Split(email, "@")[0], Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *ProjectHtmxTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	return body
}
