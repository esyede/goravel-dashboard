package feature

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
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

type ApiTokensUITestSuite struct {
	tests.FeatureSuite
	auth   *services.AuthService
	teams  *services.TeamService
	tokens *services.ApiTokenService
	owner  *models.User
	member *models.User
	team   *models.Team
	page   string
}

func TestApiTokensUITestSuite(t *testing.T) {
	suite.Run(t, new(ApiTokensUITestSuite))
}

func (s *ApiTokensUITestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.teams = services.NewTeamService()
	s.tokens = services.NewApiTokenService()

	s.owner = s.User("Budi", "budi@example.com")
	team, err := s.teams.CreateTeam(s.owner, "Acme Inc")
	s.Nil(err)
	s.team = team
	s.page = fmt.Sprintf("/teams/%d/settings/api", team.ID)

	s.member = s.User("Citra", "citra@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: team.ID, UserID: s.member.ID,
		Role: services.RoleEditor,
	}))
}

// Acceptance M14-3: a token created in the UI works against /api/v1; the raw
// value is shown once; create logs and notifies.
func (s *ApiTokensUITestSuite) TestCreateTokenShowsRawOnceAndWorks() {
	cookie := s.MemberLogin("budi@example.com")

	form := url.Values{"name": {"CI pipeline"}, "expires_at": {""}}.Encode()
	res := s.PostForm(cookie, s.page, form)
	res.AssertFound()
	s.Equal(s.page, res.Headers().Get("Location"))

	body := s.Content(s.Get(cookie, s.page))
	match := regexp.MustCompile(`value="(sk_[0-9a-f]{64})"`).FindStringSubmatch(body)
	s.Require().NotNil(match, "raw token flashes once")
	raw := match[1]

	// Show-once: the next render is empty again.
	s.NotContains(s.Content(s.Get(cookie, s.page)), `"apiToken":"sk_`)

	// The credential really works against the public API (M14-3 acceptance).
	res, err := s.Http(s.T()).WithHeader("Authorization", "Bearer "+raw).Get("/api/v1/me")
	s.Nil(err)
	res.AssertOk()

	// Logged + notified (M11 catalog).
	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "api_token.created").Where("team_id", s.team.ID).FirstOrFail(&row))

	var notification models.Notification
	s.Nil(facades.Orm().Query().Where("type", "security.api_token_created").FirstOrFail(&notification))
	s.Equal(s.owner.ID, notification.UserID)
}

// Acceptance M14-3: revoke confirms, kills the credential and is logged.
// An expiry must lie in the future (the date picker forbids the past; the
// server checks again): a token never starts out expired.
func (s *ApiTokensUITestSuite) TestExpiryMustBeInTheFuture() {
	cookie := s.MemberLogin("budi@example.com")
	count := func() int64 {
		n, err := facades.Orm().Query().Model(&models.ApiToken{}).Count()
		s.Nil(err)
		return n
	}

	yesterday := carbon.Now().SubDay().ToDateString()
	s.PostForm(cookie, s.page, url.Values{"name": {"Old"}, "expires_at": {yesterday}}.Encode()).AssertFound()
	s.Contains(s.Content(s.Get(cookie, s.page)), "Pick a date in the future.")
	s.Equal(int64(0), count())

	s.PostForm(cookie, s.page, url.Values{"name": {"Bad"}, "expires_at": {"not-a-date"}}.Encode()).AssertFound()
	s.Equal(int64(0), count())

	tomorrow := carbon.Now().AddDays(2).ToDateString()
	s.PostForm(cookie, s.page, url.Values{"name": {"Good"}, "expires_at": {tomorrow}}.Encode()).AssertFound()
	s.Equal(int64(1), count())
}

func (s *ApiTokensUITestSuite) TestRevokeKillsCredential() {
	cookie := s.MemberLogin("budi@example.com")
	raw, token, err := s.tokens.Create(s.owner, s.team, "CI", nil)
	s.Nil(err)

	res := s.PostForm(cookie, s.page, "")
	res.AssertFound()

	res, err = s.Http(s.T()).WithHeader("Authorization", "Bearer "+raw).Get("/api/v1/me")
	s.Nil(err)
	res.AssertOk()

	s.del(cookie, fmt.Sprintf("%s/%d", s.page, token.ID)).AssertFound()

	res, err = s.Http(s.T()).WithHeader("Authorization", "Bearer "+raw).Get("/api/v1/me")
	s.Nil(err)
	res.AssertUnauthorized()

	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "api_token.revoked").Where("team_id", s.team.ID).FirstOrFail(&row))

	body := s.Content(s.Get(cookie, s.page))
	s.Contains(body, flashed("team.api.revoked"))
	s.Contains(body, `label label-danger">Revoked<`)
}

// Acceptance M14-3: the page is gated to owner / manage_settings (I15).
func (s *ApiTokensUITestSuite) TestPageGatedToManagers() {
	cookie := s.MemberLogin("citra@example.com")

	res := s.Get(cookie, s.page)
	res.AssertForbidden()
	s.Get(cookie, s.page+"/docs").AssertForbidden()

	s.PostForm(cookie, s.page, url.Values{"name": {"Nope"}}.Encode()).AssertFound()
	follow := s.Content(s.Get(cookie, s.page))
	s.Contains(follow, flashed("team.forbidden"))

	count, err := facades.Orm().Query().Model(&models.ApiToken{}).Count()
	s.Nil(err)
	s.Equal(int64(0), count)

	// manage_settings opens the page and the create form.
	row := s.membership()
	row.Role = services.RoleAdmin
	s.Nil(facades.Orm().Query().Save(&row))

	s.Contains(s.Content(s.Get(cookie, s.page)), s.page+"/docs")
	docs := s.Get(cookie, s.page+"/docs")
	docs.AssertOk()
	s.Contains(s.Content(docs), "Bearer $API_TOKEN")
	s.Contains(s.Content(docs), fmt.Sprintf("/api/v1/teams/%d/members?page=1", s.team.ID))
	s.PostForm(cookie, s.page, url.Values{"name": {"Audit"}}.Encode()).AssertFound()

	count, err = facades.Orm().Query().Model(&models.ApiToken{}).Count()
	s.Nil(err)
	s.Equal(int64(1), count)
}

func (s *ApiTokensUITestSuite) membership() models.TeamUser {
	var row models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).Where("user_id", s.member.ID).FirstOrFail(&row))

	return row
}

func (s *ApiTokensUITestSuite) del(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Delete(uri, strings.NewReader(""))
	s.Nil(err)

	return res
}

// Tokens filter by status; an expired token says so.
func (s *ApiTokensUITestSuite) TestTokensFilterByStatus() {
	_, active, err := s.tokens.Create(s.owner, s.team, "Active", nil)
	s.Nil(err)
	_, expired, err := s.tokens.Create(s.owner, s.team, "Expired", nil)
	s.Nil(err)
	_, err = facades.Orm().Query().Model(&models.ApiToken{}).Where("id", expired.ID).
		Update("expires_at", carbon.NewDateTime(carbon.Now().SubDays(1)))
	s.Nil(err)
	cookie := s.MemberLogin("budi@example.com")

	onlyExpired := s.Content(s.Get(cookie, s.page+"?status=expired"))
	s.Contains(onlyExpired, fmt.Sprintf(`data-token="%d"`, expired.ID))
	s.NotContains(onlyExpired, fmt.Sprintf(`data-token="%d"`, active.ID))
	s.Contains(onlyExpired, "Expired</span>")

	onlyActive := s.Content(s.Get(cookie, s.page+"?status=active"))
	s.Contains(onlyActive, fmt.Sprintf(`data-token="%d"`, active.ID))
	s.NotContains(onlyActive, fmt.Sprintf(`data-token="%d"`, expired.ID))
}

// A team holds up to its limit of working tokens: revoked and expired ones
// free a slot, and a plan's limit overrides the admin setting (D24).
func (s *ApiTokensUITestSuite) TestTeamHoldsUpToItsLimitOfWorkingTokens() {
	cookie := s.MemberLogin("budi@example.com")
	s.Empty(services.NewSettingsService().Update(map[string]string{"limits.api_tokens": "2"}))
	_, first, err := s.tokens.Create(s.owner, s.team, "One", nil)
	s.Nil(err)
	_, _, err = s.tokens.Create(s.owner, s.team, "Two", nil)
	s.Nil(err)

	body := s.Content(s.Get(cookie, s.page))
	s.Contains(body, "2 of 2 active keys")
	s.Contains(body, `tabindex="0" title="This team already has 2 active API keys`)
	s.Contains(body, `class="btn btn-primary btn-sm" disabled`)

	res := s.PostForm(cookie, s.page, "name=Three")
	s.Equal(s.page, res.Headers().Get("Location"))
	s.Contains(s.Content(s.Get(cookie, s.page)),
		`data-message="This team already has 2 active API keys, the most it may hold. Revoke one first."`)
	s.Equal(int64(2), s.tokens.Count(s.team))

	s.Nil(s.tokens.Revoke(s.owner, s.team, first))
	s.PostForm(cookie, s.page, "name=Three").AssertFound()
	s.Contains(s.Content(s.Get(cookie, s.page)), flashed("team.api.created"))

	// An expired token does not count either.
	_, err = facades.Orm().Query().Model(&models.ApiToken{}).Where("name", "Two").Update("expires_at", carbon.NewDateTime(carbon.Now().SubDay()))
	s.Nil(err)
	s.Equal(int64(1), s.tokens.ActiveCount(s.team))

	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(services.FeatureBilling): "true"}))
	s.T().Cleanup(services.ForgetBillingCache)
	_, err = services.NewPlanService().Create(services.PlanInput{Code: "free", Name: "Free", Active: true, Default: true,
		Entitlements: services.PlanEntitlements{Limits: map[string]int{services.LimitAPITokens: 3}}})
	s.Require().Nil(err)
	services.ForgetBillingCache()

	_, _, err = s.tokens.Create(s.owner, s.team, "Four", nil)
	s.Nil(err)
	_, _, err = s.tokens.Create(s.owner, s.team, "Five", nil)
	s.Nil(err)
	_, _, err = s.tokens.Create(s.owner, s.team, "Six", nil)
	var full *services.TokenLimitError
	s.Require().ErrorAs(err, &full)
	s.Equal(3, full.Limit)
}
