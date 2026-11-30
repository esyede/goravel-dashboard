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

// The server-rendered admin panel over htmx: redirects become htmx
// navigations, invalid forms answer 422 fragments, and no page leaks a
// templ sanitization placeholder or an untranslated key.
type AdminHtmxTestSuite struct {
	suite.Suite
	tests.TestCase
	cookie *http.Cookie
	user   *models.User
}

func TestAdminHtmxTestSuite(t *testing.T) {
	suite.Run(t, new(AdminHtmxTestSuite))
}

func (s *AdminHtmxTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.Nil(facades.Orm().Query().Create(&models.Admin{Name: "Root", Email: "root@example.com", Locale: "en"}))
	raw, err := services.NewAdminAuthService().RequestMagicLink("root@example.com")
	s.Nil(err)
	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			s.cookie = cookie
		}
	}
	s.Require().NotNil(s.cookie)

	s.user = &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Budi", Email: "budi@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(s.user))
}

func (s *AdminHtmxTestSuite) htmx(method, uri, body string) testinghttp.Response {
	req := s.Http(s.T()).WithCookie(s.cookie).WithHeader("HX-Request", "true").
		WithHeader("Content-Type", "application/x-www-form-urlencoded")
	var (
		res testinghttp.Response
		err error
	)
	switch method {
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

func (s *AdminHtmxTestSuite) TestRedirectsBecomeHtmxNavigations() {
	userURL := fmt.Sprintf("/admin/users/%d", s.user.ID)

	// Migrated target → HX-Location (ajax swap, no Location header).
	res := s.htmx("POST", userURL+"/suspend", "")
	res.AssertOk()
	s.Equal(userURL, res.Headers().Get("HX-Location"))
	s.Empty(res.Headers().Get("Location"))

	// Delete goes back to the list.
	res = s.htmx("DELETE", userURL, "")
	res.AssertOk()
	s.Equal("/admin/users", res.Headers().Get("HX-Location"))

	// A target still on Svelte (/dashboard after impersonation) needs a full load.
	other := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Citra", Email: "citra@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(other))
	res = s.htmx("POST", fmt.Sprintf("/admin/users/%d/impersonate", other.ID), "")
	res.AssertOk()
	s.Equal("/dashboard", res.Headers().Get("HX-Location"))
}

func (s *AdminHtmxTestSuite) TestInvalidFormsAnswer422Fragments() {
	userURL := fmt.Sprintf("/admin/users/%d", s.user.ID)
	res := s.htmx("PATCH", userURL, url.Values{"name": {"Budi"}, "email": {"not-an-email"}, "locale": {"en"}}.Encode())
	res.AssertStatus(http.StatusUnprocessableEntity)
	body, err := res.Content()
	s.Nil(err)
	s.True(strings.HasPrefix(strings.TrimSpace(body), `<form id="user-form"`))
	s.Contains(body, `value="not-an-email"`)
	s.Contains(body, `id="email-error"`)

	res = s.htmx("PATCH", "/admin/settings", url.Values{"name": {""}, "default_locale": {"en"}}.Encode())
	res.AssertStatus(http.StatusUnprocessableEntity)
	body, err = res.Content()
	s.Nil(err)
	s.Contains(body, fieldError("name", "admin.settings.errors.name_required"))
}

// Every admin page renders without templ sanitization placeholders (e.g. a
// rejected inline handler) and without raw lang keys.
func (s *AdminHtmxTestSuite) TestPagesRenderCleanly() {
	team, err := services.NewTeamService().CreateTeam(s.user, "Acme")
	s.Nil(err)
	s.Nil(facades.Orm().Query().Create(&models.ActivityLog{
		ActorType: "user", ActorID: &s.user.ID, Action: "team.create",
		SubjectType: "team", SubjectID: &team.ID, TeamID: &team.ID,
	}))

	rawKey := regexp.MustCompile(`>\s*(ui|admin|team|project|settings|activity|app)\.[a-z_]+(\.[a-z_]+)*\s*<`)
	// Action codes are shown on purpose (monospace, in <small>); skip them.
	actionCode := regexp.MustCompile(`<small[^>]*>[a-z0-9_]+\.[a-z0-9_]+</small>`)
	pages := []string{
		"/admin/dashboard", "/admin/users", fmt.Sprintf("/admin/users/%d", s.user.ID),
		"/admin/teams", fmt.Sprintf("/admin/teams/%d", team.ID), "/admin/activity-logs",
		"/admin/logs", "/admin/settings", "/admin/features",
	}
	for _, uri := range pages {
		res, err := s.Http(s.T()).WithCookie(s.cookie).Get(uri)
		s.Nil(err)
		res.AssertOk()
		body, err := res.Content()
		s.Nil(err)
		s.NotContains(body, "templ: failed sanitization", uri)
		s.Empty(rawKey.FindString(actionCode.ReplaceAllString(body, "")), uri)
	}
}
