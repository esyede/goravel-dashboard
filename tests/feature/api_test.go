package feature

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type ApiTestSuite struct {
	suite.Suite
	tests.TestCase
	tokens   *services.ApiTokenService
	teams    *services.TeamService
	projects *services.ProjectService
	owner    *models.User
	team     *models.Team
	raw      string
}

func TestApiTestSuite(t *testing.T) {
	suite.Run(t, new(ApiTestSuite))
}

func (s *ApiTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.tokens = services.NewApiTokenService()
	s.teams = services.NewTeamService()
	s.projects = services.NewProjectService()

	s.owner = s.user("Budi", "budi@example.com")
	team, err := s.teams.CreateTeam(s.owner, "Acme Inc")
	s.Nil(err)
	s.team = team

	raw, _, err := s.tokens.Create(s.owner, s.team, "CI", nil)
	s.Nil(err)
	s.raw = raw
}

// Acceptance M14-2: 401 with the §4.7 body for missing/unknown/revoked tokens.
func (s *ApiTestSuite) TestAuthRejectsBadCredentials() {
	for name, header := range map[string]string{
		"missing":   "",
		"malformed": "Basic abc",
		"unknown":   "Bearer sk_" + strings.Repeat("0", 64),
	} {
		res := s.request(header, "GET", "/api/v1/me", "")
		res.AssertStatus(401)
		body := s.json(res)
		errorBody := body["error"].(map[string]any)
		s.Equal("unauthorized", errorBody["code"], name)
		s.Equal("Invalid or expired API token.", errorBody["message"], name)
	}

	revokedRaw, revokedToken, err := s.tokens.Create(s.owner, s.team, "Temp", nil)
	s.Nil(err)
	s.Nil(s.tokens.Revoke(s.owner, s.team, revokedToken))

	res := s.request("Bearer "+revokedRaw, "GET", "/api/v1/me", "")
	res.AssertUnauthorized()
}

// §6: GET /api/v1/me and the team detail; a foreign {team} is a 404.
func (s *ApiTestSuite) TestMeAndTeam() {
	me := s.json(s.ok("GET", "/api/v1/me", ""))["data"].(map[string]any)
	s.Equal("budi@example.com", me["email"])
	s.Equal("Budi", me["name"])
	s.Equal(float64(s.team.ID), me["team"].(map[string]any)["id"])

	team := s.json(s.ok("GET", fmt.Sprintf("/api/v1/teams/%d", s.team.ID), ""))["data"].(map[string]any)
	s.Equal("Acme Inc", team["name"])
	s.Equal(float64(s.owner.ID), team["owner_id"])
	s.Equal(float64(1), team["members_count"])

	// The token's team is the only one that exists for it (§6, I15).
	other := s.user("Citra", "citra@example.com")
	foreign, err := s.teams.CreateTeam(other, "Side Project")
	s.Nil(err)

	res := s.request("Bearer "+s.raw, "GET", fmt.Sprintf("/api/v1/teams/%d", foreign.ID), "")
	res.AssertStatus(404)
	s.Equal("not_found", s.json(res)["error"].(map[string]any)["code"])
}

// §4.7: the API is stateless — no session cookie is minted per call.
func (s *ApiTestSuite) TestNoSessionCookie() {
	res := s.ok("GET", "/api/v1/me", "")
	s.Empty(res.Headers().Values("Set-Cookie"))

	// Session-less fallbacks still answer cleanly.
	s.request("Bearer "+s.raw, "GET", "/api/v1/nope", "").AssertNotFound()
}

// §6: GET members returns permissions with the §4.7 envelope.
func (s *ApiTestSuite) TestMembersList() {
	member := s.user("Citra", "citra@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: s.team.ID, UserID: member.ID,
		Role: services.RoleAdmin,
	}))

	body := s.json(s.ok("GET", fmt.Sprintf("/api/v1/teams/%d/members", s.team.ID), ""))
	rows := body["data"].([]any)
	s.Len(rows, 2)
	s.Equal(float64(2), body["meta"].(map[string]any)["total"])

	byEmail := map[string]map[string]any{}
	for _, row := range rows {
		entry := row.(map[string]any)
		byEmail[entry["email"].(string)] = entry
	}
	s.Equal(true, byEmail["budi@example.com"]["owner"])
	s.Equal(false, byEmail["citra@example.com"]["owner"])
	s.Equal("admin", byEmail["citra@example.com"]["role"])
	s.Equal("owner", byEmail["budi@example.com"]["role"])
	permissions := byEmail["citra@example.com"]["permissions"].(map[string]any)
	s.Equal(true, permissions["manage_members"])
	s.Equal(true, permissions["manage_settings"])
}

// §6: projects list + create (manage_projects to write).
func (s *ApiTestSuite) TestProjectsListAndCreate() {
	_, err := s.projects.Create(s.owner, s.team, "Website", "Marketing site")
	s.Nil(err)

	body := s.json(s.ok("GET", fmt.Sprintf("/api/v1/teams/%d/projects", s.team.ID), ""))
	rows := body["data"].([]any)
	s.Len(rows, 1)
	s.Equal("Website", rows[0].(map[string]any)["name"])
	s.Equal(float64(1), body["meta"].(map[string]any)["total"])

	created := s.json(s.request("Bearer "+s.raw, "POST", fmt.Sprintf("/api/v1/teams/%d/projects", s.team.ID), `{"name":"App","description":"Mobile"}`).AssertCreated())
	s.Equal("App", created["data"].(map[string]any)["name"])
}

// Acceptance M14-2: validation errors are 422 with the field map in error.details.
func (s *ApiTestSuite) TestValidation422() {
	res := s.request("Bearer "+s.raw, "POST", fmt.Sprintf("/api/v1/teams/%d/projects", s.team.ID), `{"description":"no name"}`)
	res.AssertStatus(422)

	errorBody := s.json(res)["error"].(map[string]any)
	s.Equal("validation_failed", errorBody["code"])
	details := errorBody["details"].(map[string]any)
	s.NotEmpty(details["name"])
}

// Acceptance M14-2: writes without manage_projects are 403 (D13: the token
// carries the creator's current permissions).
func (s *ApiTestSuite) TestWriteRequiresManageProjects() {
	member := s.user("Citra", "citra@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: s.team.ID, UserID: member.ID,
		Role: services.RoleAdmin,
	}))

	memberRaw, _, err := s.tokens.Create(member, s.team, "Readonly", nil)
	s.Nil(err)

	// Downgraded to viewer: the token follows the member's *current* role (D13).
	s.Nil(services.NewTeamService().SetRole(s.owner, s.team, member, services.RoleViewer))

	project, err := s.projects.Create(s.owner, s.team, "Website", "")
	s.Nil(err)

	for _, write := range []struct{ method, uri, body string }{
		{"POST", fmt.Sprintf("/api/v1/teams/%d/projects", s.team.ID), `{"name":"Nope"}`},
		{"PATCH", fmt.Sprintf("/api/v1/teams/%d/projects/%d", s.team.ID, project.ID), `{"name":"Nope"}`},
		{"DELETE", fmt.Sprintf("/api/v1/teams/%d/projects/%d", s.team.ID, project.ID), ""},
	} {
		res := s.request("Bearer "+memberRaw, write.method, write.uri, write.body)
		res.AssertStatus(403)
		s.Equal("forbidden", s.json(res)["error"].(map[string]any)["code"], write.method)
	}

	// Reads stay open to every team token (§5).
	s.request("Bearer "+memberRaw, "GET", fmt.Sprintf("/api/v1/teams/%d/projects", s.team.ID), "").AssertOk()
}

// §6: project show / update / delete; foreign ids are 404 (D6).
func (s *ApiTestSuite) TestProjectLifecycle() {
	project, err := s.projects.Create(s.owner, s.team, "Website", "Old")
	s.Nil(err)

	shown := s.json(s.ok("GET", fmt.Sprintf("/api/v1/teams/%d/projects/%d", s.team.ID, project.ID), ""))["data"].(map[string]any)
	s.Equal("Website", shown["name"])

	updated := s.json(s.ok("PATCH", fmt.Sprintf("/api/v1/teams/%d/projects/%d", s.team.ID, project.ID), `{"name":"Site","description":"New"}`))["data"].(map[string]any)
	s.Equal("Site", updated["name"])
	s.Equal("New", updated["description"])

	s.request("Bearer "+s.raw, "DELETE", fmt.Sprintf("/api/v1/teams/%d/projects/%d", s.team.ID, project.ID), "").AssertNoContent()

	count, err := facades.Orm().Query().Model(&models.Project{}).Where("id", project.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), count)

	// Acceptance M14-2: cross-team ids are 404 even for existing rows.
	other := s.user("Dimas", "dimas@example.com")
	foreignTeam, err := s.teams.CreateTeam(other, "Side Project")
	s.Nil(err)
	foreignProject, err := s.projects.Create(other, foreignTeam, "Secret", "")
	s.Nil(err)

	res := s.request("Bearer "+s.raw, "GET", fmt.Sprintf("/api/v1/teams/%d/projects/%d", s.team.ID, foreignProject.ID), "")
	res.AssertStatus(404)

	res = s.request("Bearer "+s.raw, "GET", fmt.Sprintf("/api/v1/teams/%d", foreignTeam.ID), "")
	res.AssertStatus(404)
}

func (s *ApiTestSuite) user(name, email string) *models.User {
	user := &models.User{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *ApiTestSuite) ok(method, uri, body string) testinghttp.Response {
	res := s.request("Bearer "+s.raw, method, uri, body)
	res.AssertOk()

	return res
}

func (s *ApiTestSuite) request(header, method, uri, body string) testinghttp.Response {
	request := s.Http(s.T())
	if header != "" {
		request = request.WithHeader("Authorization", header)
	}
	if body != "" {
		request = request.WithHeader("Content-Type", "application/json")
	}

	reader := strings.NewReader(body)

	var res testinghttp.Response
	var err error

	switch method {
	case "GET":
		res, err = request.Get(uri)
	case "POST":
		res, err = request.Post(uri, reader)
	case "PATCH":
		res, err = request.Patch(uri, reader)
	case "DELETE":
		res, err = request.Delete(uri, reader)
	}

	s.Nil(err)

	return res
}

func (s *ApiTestSuite) json(res testinghttp.Response) map[string]any {
	raw, err := res.Content()
	s.Nil(err)

	var payload map[string]any
	s.Nil(json.Unmarshal([]byte(raw), &payload))

	return payload
}

// The admin project limit applies to the API too.
func (s *ApiTestSuite) TestProjectLimitIs422() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"limits.team_projects": "1"}))
	defer func() { s.Empty(services.NewSettingsService().Update(map[string]string{"limits.team_projects": "0"})) }()
	existing, err := facades.Orm().Query().Model(&models.Project{}).Where("team_id", s.team.ID).Count()
	s.Nil(err)
	if existing == 0 {
		s.request("Bearer "+s.raw, "POST", fmt.Sprintf("/api/v1/teams/%d/projects", s.team.ID), `{"name":"First"}`).AssertCreated()
	}

	res := s.request("Bearer "+s.raw, "POST", fmt.Sprintf("/api/v1/teams/%d/projects", s.team.ID), `{"name":"Over"}`)
	res.AssertStatus(422)
	body, err := res.Content()
	s.Nil(err)
	s.Contains(body, `"code":"project_limit_reached"`)
}
