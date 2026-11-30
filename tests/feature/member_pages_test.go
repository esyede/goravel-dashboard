package feature

import (
	"fmt"
	"net/http"
	"regexp"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

// Every server-rendered member page renders without templ sanitization
// placeholders or raw lang keys, and keeps the team context in the shell.
type MemberPagesTestSuite struct {
	suite.Suite
	tests.TestCase
}

func TestMemberPagesTestSuite(t *testing.T) {
	suite.Run(t, new(MemberPagesTestSuite))
}

func (s *MemberPagesTestSuite) SetupTest() {
	s.TruncateAllTables()
}

func (s *MemberPagesTestSuite) login(email string) *http.Cookie {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Ayu", Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))
	raw, err := services.NewAuthService().RequestMagicLink(email)
	s.Nil(err)
	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}
	s.FailNow("session cookie missing")

	return nil
}

func (s *MemberPagesTestSuite) assertClean(cookie *http.Cookie, uri string) string {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)
	res.AssertOk()
	body, err := res.Content()
	s.Nil(err)

	rawKey := regexp.MustCompile(`>\s*(ui|admin|team|project|settings|activity|app|notifications|impersonation)\.[a-z_]+(\.[a-z_]+)*\s*<`)
	actionCode := regexp.MustCompile(`<small[^>]*>[a-z0-9_]+\.[a-z0-9_]+</small>`)
	s.NotContains(body, "templ: failed sanitization", uri)
	s.Empty(rawKey.FindString(actionCode.ReplaceAllString(body, "")), uri)

	return body
}

func (s *MemberPagesTestSuite) TestPagesRenderCleanly() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"security.two_factor_enabled": "true"}))

	cookie := s.login("ayu@example.com")
	var user models.User
	s.Nil(facades.Orm().Query().Where("email", "ayu@example.com").FirstOrFail(&user))

	// No team yet: the create page and a "Create team" nav entry.
	body := s.assertClean(cookie, "/teams/create")
	s.Contains(body, `href="/teams/create"`)

	team, err := services.NewTeamService().CreateTeam(&user, "Acme")
	s.Nil(err)
	project, err := services.NewProjectService().Create(&user, team, "Website", "")
	s.Nil(err)
	base := fmt.Sprintf("/teams/%d", team.ID)

	for _, uri := range []string{
		base + "/dashboard", base + "/projects", base + "/projects/create",
		fmt.Sprintf("%s/projects/%d", base, project.ID), fmt.Sprintf("%s/projects/%d/edit", base, project.ID),
		base + "/settings/general", base + "/settings/members", base + "/settings/api", base + "/activity",
		"/notifications", "/settings/profile", "/settings/two-factor",
	} {
		body := s.assertClean(cookie, uri)
		// The shell always knows the team, also outside /teams/{team}.
		s.Contains(body, "<b>Acme</b>", uri)
		s.NotContains(body, `href="/teams/create"`, uri)
	}
}
