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
	tests.FeatureSuite
	tokens *services.ApiTokenService
	teams  *services.TeamService
	owner  *models.User
	team   *models.Team
	raw    string
}

func TestApiTestSuite(t *testing.T) {
	suite.Run(t, new(ApiTestSuite))
}

func (s *ApiTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.tokens = services.NewApiTokenService()
	s.teams = services.NewTeamService()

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

// D13: a token carries the creator's *current* role, so a downgrade shows up
// immediately; reads stay open to every team token (§5).
func (s *ApiTestSuite) TestTokenRevokedWhenRoleLosesSettings() {
	member := s.user("Citra", "citra@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: s.team.ID, UserID: member.ID,
		Role: services.RoleAdmin,
	}))

	memberRaw, _, err := s.tokens.Create(member, s.team, "Readonly", nil)
	s.Nil(err)
	s.request("Bearer "+memberRaw, "GET", fmt.Sprintf("/api/v1/teams/%d/members", s.team.ID), "").AssertOk()

	// Tokens are minted with manage_settings: a role without it loses them.
	s.Nil(services.NewTeamService().SetRole(s.owner, s.team, member, services.RoleViewer))
	s.request("Bearer "+memberRaw, "GET", fmt.Sprintf("/api/v1/teams/%d/members", s.team.ID), "").AssertUnauthorized()

	// The owner's own token is untouched.
	s.request("Bearer "+s.raw, "GET", fmt.Sprintf("/api/v1/teams/%d/members", s.team.ID), "").AssertOk()
}

// Whatever changed the membership, a token works only while its creator
// still holds manage_settings in the team; one that no longer does is
// revoked on its next use.
func (s *ApiTestSuite) TestTokenNeedsCreatorsCurrentRight() {
	member := s.user("Citra", "citra@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: s.team.ID, UserID: member.ID, Role: services.RoleAdmin}))
	memberRaw, token, err := s.tokens.Create(member, s.team, "Ops", nil)
	s.Nil(err)
	uri := fmt.Sprintf("/api/v1/teams/%d/members", s.team.ID)
	s.request("Bearer "+memberRaw, "GET", uri, "").AssertOk()

	// Demoted without going through SetRole (and its revocation).
	_, err = facades.Orm().Query().Table("team_user").Where("team_id", s.team.ID).Where("user_id", member.ID).
		Update("role", services.RoleViewer)
	s.Nil(err)
	s.request("Bearer "+memberRaw, "GET", uri, "").AssertUnauthorized()
	var fresh models.ApiToken
	s.Nil(facades.Orm().Query().Where("id", token.ID).First(&fresh))
	s.NotNil(fresh.RevokedAt, "revoked, so a later promotion does not revive it")

	// Removed outright: the same.
	other := s.user("Dewi", "dewi@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: s.team.ID, UserID: other.ID, Role: services.RoleAdmin}))
	otherRaw, _, err := s.tokens.Create(other, s.team, "Dewi", nil)
	s.Nil(err)
	s.request("Bearer "+otherRaw, "GET", uri, "").AssertOk()
	_, err = facades.Orm().Query().Table("team_user").Where("team_id", s.team.ID).Where("user_id", other.ID).Delete()
	s.Nil(err)
	s.request("Bearer "+otherRaw, "GET", uri, "").AssertUnauthorized()

	// The owner's token is untouched.
	s.request("Bearer "+s.raw, "GET", uri, "").AssertOk()
}

// The projects module is gone: its endpoints answer the 404 envelope.
func (s *ApiTestSuite) TestProjectEndpointsGone() {
	for _, method := range []string{"GET", "POST"} {
		res := s.request("Bearer "+s.raw, method, fmt.Sprintf("/api/v1/teams/%d/projects", s.team.ID), `{"name":"Nope"}`)
		res.AssertNotFound()
	}
	s.request("Bearer "+s.raw, "GET", fmt.Sprintf("/api/v1/teams/%d/projects/1", s.team.ID), "").AssertNotFound()
}

// The requests a token may make per minute come from the API feature.
func (s *ApiTestSuite) TestRateFollowsItsSetting() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"api.rate_per_minute": "2"}))
	for range 2 {
		res := s.request("Basic one", "GET", "/api/v1/me", "")
		res.AssertUnauthorized()
		s.Equal("2", res.Headers().Get("X-RateLimit-Limit"))
	}
	limited := s.request("Basic one", "GET", "/api/v1/me", "")
	limited.AssertTooManyRequests()
	body, err := limited.Json()
	s.Nil(err)
	s.Equal(map[string]any{"message": "Too many requests. Slow down.", "code": "rate_limited"}, body["error"])
	s.NotEmpty(limited.Headers().Get("Retry-After"))
}

// A team's tokens share limits.api_team_rate_per_minute besides their own
// rate; the 429 carries the team's limit.
func (s *ApiTestSuite) TestTeamTokensShareOneRate() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"limits.api_team_rate_per_minute": "3"}))
	second, _, err := s.tokens.Create(s.owner, s.team, "Two", nil)
	s.Nil(err)

	for _, raw := range []string{s.raw, second, s.raw} {
		s.request("Bearer "+raw, "GET", "/api/v1/me", "").AssertOk()
	}
	limited := s.request("Bearer "+second, "GET", "/api/v1/me", "")
	limited.AssertTooManyRequests()
	s.Equal("3", limited.Headers().Get("X-RateLimit-Limit"))
	s.Equal("0", limited.Headers().Get("X-RateLimit-Remaining"))
	s.NotEmpty(limited.Headers().Get("Retry-After"))
	body, err := limited.Json()
	s.Nil(err)
	s.Equal(map[string]any{"message": "Too many requests. Slow down.", "code": "rate_limited"}, body["error"])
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
