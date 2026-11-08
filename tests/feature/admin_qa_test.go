package feature

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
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

// AdminQATestSuite is the M9-4 gate: every implemented /admin/* route from the
// §6 map answers as expected against seeded data.
type AdminQATestSuite struct {
	suite.Suite
	tests.TestCase
	auth *services.AdminAuthService
}

func TestAdminQATestSuite(t *testing.T) {
	suite.Run(t, new(AdminQATestSuite))
}

func (s *AdminQATestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAdminAuthService()
}

func (s *AdminQATestSuite) TestEveryAdminRouteClicksThrough() {
	// Seed: admin + a member with a team so detail pages have content.
	s.Nil(facades.Orm().Query().Create(&models.Admin{Name: "Root", Email: "admin@saas.test", Locale: "en"}))
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Budi", Email: "budi@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))
	team, err := services.NewTeamService().CreateTeam(user, "Acme")
	s.Nil(err)
	s.Nil(facades.Orm().Query().Create(&models.ActivityLog{
		ActorType: "user", ActorID: &user.ID, Action: "auth.login",
		SubjectType: "user", SubjectID: &user.ID, TeamID: &team.ID,
	}))

	// Guest pages + entry redirect.
	s.get(nil, "/admin/login").AssertOk()
	s.expectFound("/admin", "/admin/login")

	cookie := s.login()

	res, err := s.Http(s.T()).WithCookie(cookie).Get("/admin")
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/dashboard", res.Headers().Get("Location"))

	// Every implemented GET route answers 200.
	for _, path := range []string{
		"/admin/dashboard",
		"/admin/users",
		"/admin/users/export",
		"/admin/users/" + sid(user.ID),
		"/admin/activity-logs",
		"/admin/logs",
		"/admin/settings",
		"/admin/admins",
		"/admin/email-templates", // placeholder until M10
	} {
		s.get(cookie, path).AssertOk()
	}

	// Log viewer detail + download need a real file (M8-3).
	s.Nil(os.WriteFile(filepath.Join(services.LogDir, "qa.log"), []byte("hello\n"), 0o644))
	s.get(cookie, "/admin/logs/qa.log").AssertOk()
	s.get(cookie, "/admin/logs/qa.log/download").AssertOk()
	s.delete(cookie, "/admin/logs/qa.log").AssertFound()

	// Write routes from the §6 map.
	form := url.Values{"name": {"QA"}, "email": {"qa@saas.test"}}.Encode()
	s.postForm(cookie, "/admin/admins", form).AssertFound()

	var created models.Admin
	s.Nil(facades.Orm().Query().Where("email", "qa@saas.test").FirstOrFail(&created))

	edit := url.Values{"name": {"QA Edit"}, "email": {"qa@saas.test"}}.Encode()
	s.patchForm(cookie, "/admin/admins/"+sid(created.ID), edit).AssertFound()

	s.postForm(cookie, "/admin/admins/"+sid(created.ID)+"/deactivate", "").AssertFound()

	s.postForm(cookie, "/admin/admins", url.Values{"name": {"QA2"}, "email": {"qa2@saas.test"}}.Encode()).AssertFound()
	var second models.Admin
	s.Nil(facades.Orm().Query().Where("email", "qa2@saas.test").FirstOrFail(&second))
	s.postForm(cookie, "/admin/admins/"+sid(second.ID)+"/deactivate", "").AssertFound()

	settings := url.Values{
		"name": {"SaaS Starter"}, "support_email": {"help@saas.test"},
		"default_locale": {"en"}, "signup_enabled": {"true"},
		"maintenance": {"false"}, "require_admin_2fa": {"false"},
	}.Encode()
	s.patchForm(cookie, "/admin/settings", settings).AssertFound()

	userForm := url.Values{"name": {"Budi"}, "email": {"budi@example.com"}, "locale": {"en"}}.Encode()
	s.patchForm(cookie, "/admin/users/"+sid(user.ID), userForm).AssertFound()
	s.postForm(cookie, "/admin/users/"+sid(user.ID)+"/suspend", "").AssertFound()
	s.postForm(cookie, "/admin/users/"+sid(user.ID)+"/unsuspend", "").AssertFound()
	s.postForm(cookie, "/admin/users/"+sid(user.ID)+"/impersonate", "").AssertFound()
	s.postForm(cookie, "/impersonation/exit", "").AssertFound()
	s.postForm(cookie, "/admin/logout", "").AssertFound()
}

func sid(value uint) string {
	return strconv.FormatUint(uint64(value), 10)
}

func (s *AdminQATestSuite) login() *http.Cookie {
	raw, err := s.auth.RequestMagicLink("admin@saas.test")
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.session(res)
}

func (s *AdminQATestSuite) expectFound(path, location string) {
	res, err := s.Http(s.T()).Get(path)
	s.Nil(err)
	res.AssertFound()
	s.Equal(location, res.Headers().Get("Location"))
}

func (s *AdminQATestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *AdminQATestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	if cookie == nil {
		res, err := s.Http(s.T()).Get(uri)
		s.Nil(err)

		return res
	}

	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *AdminQATestSuite) postForm(cookie *http.Cookie, uri, form string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(uri, strings.NewReader(form))
	s.Nil(err)

	return res
}

func (s *AdminQATestSuite) patchForm(cookie *http.Cookie, uri, form string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(uri, strings.NewReader(form))
	s.Nil(err)

	return res
}

func (s *AdminQATestSuite) delete(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Delete(uri, nil)
	s.Nil(err)

	return res
}
