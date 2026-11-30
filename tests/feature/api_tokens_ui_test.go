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
	suite.Suite
	tests.TestCase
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

	s.owner = s.user("Budi", "budi@example.com")
	team, err := s.teams.CreateTeam(s.owner, "Acme Inc")
	s.Nil(err)
	s.team = team
	s.page = fmt.Sprintf("/teams/%d/settings/api", team.ID)

	s.member = s.user("Citra", "citra@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: team.ID, UserID: s.member.ID,
		Role: services.RoleEditor,
	}))
}

// Acceptance M14-3: a token created in the UI works against /api/v1; the raw
// value is shown once; create logs and notifies.
func (s *ApiTokensUITestSuite) TestCreateTokenShowsRawOnceAndWorks() {
	cookie := s.login("budi@example.com")

	form := url.Values{"name": {"CI pipeline"}, "expires_at": {""}}.Encode()
	res := s.post(cookie, s.page, form)
	res.AssertFound()
	s.Equal(s.page, res.Headers().Get("Location"))

	body := s.content(s.get(cookie, s.page))
	match := regexp.MustCompile(`value="(sk_[0-9a-f]{64})"`).FindStringSubmatch(body)
	s.Require().NotNil(match, "raw token flashes once")
	raw := match[1]

	// Show-once: the next render is empty again.
	s.NotContains(s.content(s.get(cookie, s.page)), `"apiToken":"sk_`)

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
func (s *ApiTokensUITestSuite) TestRevokeKillsCredential() {
	cookie := s.login("budi@example.com")
	raw, token, err := s.tokens.Create(s.owner, s.team, "CI", nil)
	s.Nil(err)

	res := s.post(cookie, s.page, "")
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

	body := s.content(s.get(cookie, s.page))
	s.Contains(body, flashed("team.api.revoked"))
	s.Contains(body, `label dot label-danger">Revoked<`)
}

// Acceptance M14-3: the page is gated to owner / manage_settings (I15).
func (s *ApiTokensUITestSuite) TestPageGatedToManagers() {
	cookie := s.login("citra@example.com")

	res := s.get(cookie, s.page)
	res.AssertForbidden()

	s.post(cookie, s.page, url.Values{"name": {"Nope"}}.Encode()).AssertFound()
	follow := s.content(s.get(cookie, s.page))
	s.Contains(follow, flashed("team.forbidden"))

	count, err := facades.Orm().Query().Model(&models.ApiToken{}).Count()
	s.Nil(err)
	s.Equal(int64(0), count)

	// manage_settings opens the page and the create form.
	row := s.membership()
	row.Role = services.RoleAdmin
	s.Nil(facades.Orm().Query().Save(&row))

	s.get(cookie, s.page).AssertOk()
	s.post(cookie, s.page, url.Values{"name": {"Audit"}}.Encode()).AssertFound()

	count, err = facades.Orm().Query().Model(&models.ApiToken{}).Count()
	s.Nil(err)
	s.Equal(int64(1), count)
}

func (s *ApiTokensUITestSuite) membership() models.TeamUser {
	var row models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).Where("user_id", s.member.ID).FirstOrFail(&row))

	return row
}

func (s *ApiTokensUITestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *ApiTokensUITestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.session(res)
}

func (s *ApiTokensUITestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *ApiTokensUITestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *ApiTokensUITestSuite) post(cookie *http.Cookie, uri, form string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(uri, strings.NewReader(form))
	s.Nil(err)

	return res
}

func (s *ApiTokensUITestSuite) del(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Delete(uri, strings.NewReader(""))
	s.Nil(err)

	return res
}

func (s *ApiTokensUITestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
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
	cookie := s.login("budi@example.com")

	onlyExpired := s.content(s.get(cookie, s.page+"?status=expired"))
	s.Contains(onlyExpired, fmt.Sprintf(`data-token="%d"`, expired.ID))
	s.NotContains(onlyExpired, fmt.Sprintf(`data-token="%d"`, active.ID))
	s.Contains(onlyExpired, "Expired</span>")

	onlyActive := s.content(s.get(cookie, s.page+"?status=active"))
	s.Contains(onlyActive, fmt.Sprintf(`data-token="%d"`, active.ID))
	s.NotContains(onlyActive, fmt.Sprintf(`data-token="%d"`, expired.ID))
}
