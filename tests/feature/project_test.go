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

type ProjectFlowTestSuite struct {
	suite.Suite
	tests.TestCase
	auth     *services.AuthService
	teams    *services.TeamService
	projects *services.ProjectService
}

func TestProjectFlowTestSuite(t *testing.T) {
	suite.Run(t, new(ProjectFlowTestSuite))
}

func (s *ProjectFlowTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.teams = services.NewTeamService()
	s.projects = services.NewProjectService()
}

func (s *ProjectFlowTestSuite) TestProjectCRUD() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	cookie := s.login("ayu@example.com")

	// Create.
	created, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(fmt.Sprintf("/teams/%d/projects/create", team.ID),
			strings.NewReader(s.form("Website", "Marketing site")))
	s.Nil(err)
	created.AssertFound()
	s.Equal(fmt.Sprintf("/teams/%d/projects", team.ID), created.Headers().Get("Location"))

	var project models.Project
	s.Nil(facades.Orm().Query().Where("team_id", team.ID).FirstOrFail(&project))
	s.Equal("Website", project.Name)

	index, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/projects", team.ID))
	s.Nil(err)
	index.AssertOk()
	s.Contains(s.content(index), flashed("project.created"))
	s.Contains(s.content(index), "Website")

	// Update.
	updated, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d/projects/%d", team.ID, project.ID),
			strings.NewReader(s.form("Website v2", "Rewritten")))
	s.Nil(err)
	updated.AssertFound()

	var check models.Project
	s.Nil(facades.Orm().Query().Where("id", project.ID).FirstOrFail(&check))
	s.Equal("Website v2", check.Name)

	edit, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/projects/%d/edit", team.ID, project.ID))
	s.Nil(err)
	edit.AssertOk()
	s.Contains(s.content(edit), "Website v2")

	show, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/projects/%d", team.ID, project.ID))
	s.Nil(err)
	show.AssertOk()
	s.Contains(s.content(show), "Rewritten")

	// Delete.
	deleted, err := s.Http(s.T()).WithCookie(cookie).
		Delete(fmt.Sprintf("/teams/%d/projects/%d", team.ID, project.ID), nil)
	s.Nil(err)
	deleted.AssertFound()

	total, err := facades.Orm().Query().Model(&models.Project{}).Where("team_id", team.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)
}

func (s *ProjectFlowTestSuite) TestCrossTeamIsolation() {
	owner := s.user("Ayu", "ayu@example.com")
	teamA, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	project, err := s.projects.Create(owner, teamA, "Secret", "Team A only")
	s.Nil(err)

	bobi := s.user("Bobi", "bobi@example.com")
	teamB, err := s.teams.CreateTeam(bobi, "Beta")
	s.Nil(err)
	cookie := s.login("bobi@example.com")

	id := fmt.Sprint(project.ID)
	for _, res := range []testinghttp.Response{
		s.get(cookie, fmt.Sprintf("/teams/%d/projects/%s", teamB.ID, id)),
		s.get(cookie, fmt.Sprintf("/teams/%d/projects/%s/edit", teamB.ID, id)),
	} {
		res.AssertStatus(404)
	}

	patched, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d/projects/%s", teamB.ID, id), strings.NewReader(s.form("Hacked", "")))
	s.Nil(err)
	patched.AssertStatus(404)

	deleted, err := s.Http(s.T()).WithCookie(cookie).
		Delete(fmt.Sprintf("/teams/%d/projects/%s", teamB.ID, id), nil)
	s.Nil(err)
	deleted.AssertStatus(404)

	// Team A's project survives and stays invisible in team B's list.
	var check models.Project
	s.Nil(facades.Orm().Query().Where("id", project.ID).FirstOrFail(&check))
	s.Equal("Secret", check.Name)

	index, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/projects", teamB.ID))
	s.Nil(err)
	index.AssertOk()
	s.NotContains(s.content(index), "Secret")
}

func (s *ProjectFlowTestSuite) TestWriteRequiresManageProjects() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	project, err := s.projects.Create(owner, team, "Website", "")
	s.Nil(err)

	s.user("Budi", "budi@example.com")
	var budiModel models.User
	s.Nil(facades.Orm().Query().Where("email", "budi@example.com").FirstOrFail(&budiModel))
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: team.ID,
		UserID: budiModel.ID,
		Role:   services.RoleViewer,
	}))
	cookie := s.login("budi@example.com")

	// Reads stay open to every member (§5).
	index, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/projects", team.ID))
	s.Nil(err)
	index.AssertOk()
	s.Contains(s.content(index), "Website")

	// Writes are denied.
	created, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(fmt.Sprintf("/teams/%d/projects/create", team.ID), strings.NewReader(s.form("Sneaky", "")))
	s.Nil(err)
	created.AssertFound()
	s.Equal(fmt.Sprintf("/teams/%d/projects", team.ID), created.Headers().Get("Location"))

	follow, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/projects/create", team.ID))
	s.Nil(err)
	s.Contains(s.content(follow), flashed("team.forbidden"))

	updated, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d/projects/%d", team.ID, project.ID), strings.NewReader(s.form("Hacked", "")))
	s.Nil(err)
	updated.AssertFound()

	deleted, err := s.Http(s.T()).WithCookie(cookie).
		Delete(fmt.Sprintf("/teams/%d/projects/%d", team.ID, project.ID), nil)
	s.Nil(err)
	deleted.AssertFound()

	var check models.Project
	s.Nil(facades.Orm().Query().Where("id", project.ID).FirstOrFail(&check))
	s.Equal("Website", check.Name)

	total, err := facades.Orm().Query().Model(&models.Project{}).Where("team_id", team.ID).Count()
	s.Nil(err)
	s.Equal(int64(1), total)
}

func (s *ProjectFlowTestSuite) TestValidationLimits() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	cookie := s.login("ayu@example.com")

	// Empty name rejected.
	empty, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(fmt.Sprintf("/teams/%d/projects/create", team.ID), strings.NewReader(s.form("", "")))
	s.Nil(err)
	empty.AssertStatus(422)

	// Name > 120 chars rejected.
	long, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(fmt.Sprintf("/teams/%d/projects/create", team.ID), strings.NewReader(s.form(strings.Repeat("x", 121), "")))
	s.Nil(err)
	long.AssertStatus(422)

	// Description > 2000 chars rejected.
	verbose, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(fmt.Sprintf("/teams/%d/projects/create", team.ID), strings.NewReader(s.form("Ok", strings.Repeat("y", 2001))))
	s.Nil(err)
	verbose.AssertStatus(422)

	total, err := facades.Orm().Query().Model(&models.Project{}).Where("team_id", team.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)
}

func (s *ProjectFlowTestSuite) form(name, description string) string {
	return url.Values{"name": {name}, "description": {description}}.Encode()
}

func (s *ProjectFlowTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *ProjectFlowTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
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

func (s *ProjectFlowTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *ProjectFlowTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}

// The list searches, filters by created/updated date, orders and pages.
func (s *ProjectFlowTestSuite) TestIndexSearchFilterSortAndPaginate() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	for i := 1; i <= 27; i++ {
		_, err := s.projects.Create(owner, team, fmt.Sprintf("Project %02d", i), "")
		s.Nil(err)
	}
	old, err := s.projects.Create(owner, team, "Archive", "legacy site")
	s.Nil(err)
	_, err = facades.Orm().Query().Model(&models.Project{}).Where("id", old.ID).
		Update(map[string]any{"created_at": carbon.NewDateTime(carbon.Parse("2020-05-10 12:00:00")), "updated_at": carbon.NewDateTime(carbon.Parse("2020-05-11 12:00:00"))})
	s.Nil(err)
	cookie := s.login("ayu@example.com")
	base := fmt.Sprintf("/teams/%d/projects", team.ID)

	first := s.content(s.get(cookie, base))
	s.Contains(first, `data-total="28"`)
	s.Equal(25, strings.Count(first, "data-project="))
	s.Contains(first, "?page=2")

	found := s.content(s.get(cookie, base+"?q=LEGACY"))
	s.Contains(found, `data-total="1"`)
	s.Contains(found, "<strong>Archive</strong>")

	s.Contains(s.content(s.get(cookie, base+"?from=2020-05-10&to=2020-05-10")), `data-total="1"`)
	s.Contains(s.content(s.get(cookie, base+"?date=updated&from=2020-05-10&to=2020-05-10")), `data-total="0"`)
	s.Contains(s.content(s.get(cookie, base+"?date=updated&from=2020-05-11&to=2020-05-11")), `data-total="1"`)

	byName := s.content(s.get(cookie, base+"?sort=name"))
	s.Less(strings.Index(byName, "<strong>Archive</strong>"), strings.Index(byName, "<strong>Project 01</strong>"))

	none := s.content(s.get(cookie, base+"?q=nothing-like-this"))
	s.Contains(none, `data-total="0"`)
}
