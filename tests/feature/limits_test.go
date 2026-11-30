package feature

import (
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

// The team invite limit (invited people) is an admin setting.
type LimitsTestSuite struct {
	suite.Suite
	tests.TestCase
	auth      *services.AuthService
	adminAuth *services.AdminAuthService
	settings  *services.SettingsService
}

func TestLimitsTestSuite(t *testing.T) {
	suite.Run(t, new(LimitsTestSuite))
}

func (s *LimitsTestSuite) SetupTest() {
	s.TruncateAllTables()
	services.ForgetSettingsCache()
	s.auth = services.NewAuthService()
	s.adminAuth = services.NewAdminAuthService()
	s.settings = services.NewSettingsService()
}

func (s *LimitsTestSuite) TestDefaultsAndValidation() {
	s.Equal(5, services.TeamInviteLimit())

	s.NotEmpty(s.settings.Update(map[string]string{"limits.team_invites": "0"}))
	s.NotEmpty(s.settings.Update(map[string]string{"limits.team_invites": "abc"}))
	// The retired project limit is no longer a whitelisted key.
	s.NotEmpty(s.settings.Update(map[string]string{"limits.team_projects": "3"}))
	s.Empty(s.settings.Update(map[string]string{"limits.team_invites": "8"}))
	s.Equal(8, services.TeamInviteLimit())
}

// The admin settings page edits the limit; leaving it out keeps it.
func (s *LimitsTestSuite) TestAdminEditsLimits() {
	s.Nil(facades.Orm().Query().Create(&models.Admin{Name: "Root", Email: "admin@saas.test", Locale: "en"}))
	admin := s.adminLogin("admin@saas.test")

	page := s.content(s.get(admin, "/admin/settings"))
	s.Contains(page, `name="team_invite_limit" value="5"`)
	s.NotContains(page, "team_project_limit")

	// A stray project limit field from an old form is ignored.
	form := "name=SaaS&default_locale=en&signup_enabled=true&team_invite_limit=12&team_project_limit=4"
	s.patch(admin, "/admin/settings", form).AssertFound()
	s.Equal(12, services.TeamInviteLimit())

	s.patch(admin, "/admin/settings", "name=SaaS&default_locale=en&signup_enabled=true").AssertFound()
	s.Equal(12, services.TeamInviteLimit())

	// Out-of-range values are refused and nothing is stored.
	s.patch(admin, "/admin/settings", "name=SaaS&default_locale=en&team_invite_limit=0").AssertFound()
	s.Equal(12, services.TeamInviteLimit())
}

// The invite limit follows the setting.
func (s *LimitsTestSuite) TestInviteLimitFollowsSetting() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := services.NewTeamService().CreateTeam(owner, "Acme")
	s.Nil(err)
	s.Empty(s.settings.Update(map[string]string{"limits.team_invites": "1"}))

	invites := services.NewInvitationService()
	_, err = invites.Invite(owner, team, "one@example.com", services.RoleEditor)
	s.Nil(err)
	_, err = invites.Invite(owner, team, "two@example.com", services.RoleEditor)
	s.ErrorIs(err, services.ErrTeamMemberLimit)

	s.Empty(s.settings.Update(map[string]string{"limits.team_invites": "2"}))
	_, err = invites.Invite(owner, team, "two@example.com", services.RoleEditor)
	s.Nil(err)
}

func (s *LimitsTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *LimitsTestSuite) adminLogin(email string) *http.Cookie {
	raw, err := s.adminAuth.RequestMagicLink(email)
	s.Nil(err)
	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)

	return s.cookie(res)
}

func (s *LimitsTestSuite) cookie(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}
	s.FailNow("session cookie missing")

	return nil
}

func (s *LimitsTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *LimitsTestSuite) patch(cookie *http.Cookie, uri, form string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).WithHeader("Content-Type", "application/x-www-form-urlencoded").Patch(uri, strings.NewReader(form))
	s.Nil(err)

	return res
}

func (s *LimitsTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	return body
}
