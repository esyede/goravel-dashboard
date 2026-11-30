package feature

import (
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

type AdminAuthFlowTestSuite struct {
	suite.Suite
	tests.TestCase
	auth *services.AdminAuthService
}

func TestAdminAuthFlowTestSuite(t *testing.T) {
	suite.Run(t, new(AdminAuthFlowTestSuite))
}

func (s *AdminAuthFlowTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAdminAuthService()
}

func (s *AdminAuthFlowTestSuite) TestAdminLoginLogoutFlow() {
	admin := s.admin("Root", "admin@saas.test")

	raw, err := s.auth.RequestMagicLink("admin@saas.test")
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/dashboard", res.Headers().Get("Location"))

	cookie := s.session(res)

	dashboard := s.get(cookie, "/admin/dashboard")
	dashboard.AssertOk()
	s.Contains(s.content(dashboard), `data-stat="total_users"`)

	panel, err := s.Http(s.T()).WithCookie(cookie).Get("/admin")
	s.Nil(err)
	panel.AssertFound()
	s.Equal("/admin/dashboard", panel.Headers().Get("Location"))

	s.Nil(facades.Orm().Query().Where("id", admin.ID).FirstOrFail(&admin))
	s.NotNil(admin.LastLoginAt)

	logout, err := s.Http(s.T()).WithCookie(cookie).Post("/admin/logout", nil)
	s.Nil(err)
	logout.AssertFound()
	s.Equal("/admin/login", logout.Headers().Get("Location"))

	// The panel is gone for the logged-out session.
	after := s.get(cookie, "/admin/dashboard")
	after.AssertFound()
	s.Equal("/admin/login", after.Headers().Get("Location"))
}

func (s *AdminAuthFlowTestSuite) TestMagicLinkPOSTCreatesToken() {
	admin := s.admin("Root", "admin@saas.test")

	form := url.Values{"email": {"Admin@Saas.Test"}}.Encode()
	res, err := s.Http(s.T()).WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/admin/login/magic-link", strings.NewReader(form))
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/login", res.Headers().Get("Location"))

	var token models.AdminAuthToken
	s.Nil(facades.Orm().Query().Where("email", "admin@saas.test").FirstOrFail(&token))
	s.NotNil(token.AdminID)
	s.Equal(admin.ID, *token.AdminID)
	s.Nil(token.UsedAt)

	follow := s.get(s.session(res), "/admin/login")
	s.Contains(s.content(follow), alerted("success", "admin.magic_link_sent"))
}

func (s *AdminAuthFlowTestSuite) TestGuestsAndMembersBlocked() {
	// Guest: straight to the admin login.
	guest, err := s.Http(s.T()).Get("/admin/dashboard")
	s.Nil(err)
	guest.AssertFound()
	s.Equal("/admin/login", guest.Headers().Get("Location"))

	// A logged-in member cannot reach the panel (D7).
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Ayu", Email: "ayu@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))
	userAuth := services.NewAuthService()
	raw, err := userAuth.RequestMagicLink("ayu@example.com")
	s.Nil(err)
	login, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	member := s.session(login)

	blocked, err := s.Http(s.T()).WithCookie(member).Get("/admin/dashboard")
	s.Nil(err)
	blocked.AssertFound()
	s.Equal("/admin/login", blocked.Headers().Get("Location"))

	// And the admin login page bounces them back to the member app.
	bounce, err := s.Http(s.T()).WithCookie(member).Get("/admin/login")
	s.Nil(err)
	bounce.AssertFound()
	s.Equal("/dashboard", bounce.Headers().Get("Location"))
}

func (s *AdminAuthFlowTestSuite) TestSuspendedAdminBlocked() {
	admin := s.admin("Root", "admin@saas.test")
	raw, err := s.auth.RequestMagicLink("admin@saas.test")
	s.Nil(err)

	// Suspension applies immediately: the guard reloads every request (I9).
	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	cookie := s.session(res)

	admin.SuspendedAt = carbon.NewDateTime(carbon.Now())
	s.Nil(facades.Orm().Query().Save(admin))

	blocked := s.get(cookie, "/admin/dashboard")
	blocked.AssertFound()
	s.Equal("/admin/login", blocked.Headers().Get("Location"))
	// Invalidate rotates the session id: the browser carries the new cookie.
	follow := s.get(s.session(blocked), "/admin/login")
	s.Contains(s.content(follow), alerted("danger", "admin.suspended"))

	// And a suspended admin cannot consume a magic link either (I9).
	second, err := s.auth.RequestMagicLink("admin@saas.test")
	s.Nil(err)
	consumed, err := s.Http(s.T()).Get("/admin/login/magic/" + second)
	s.Nil(err)
	consumed.AssertFound()
	s.Equal("/admin/login", consumed.Headers().Get("Location"))
	s.Contains(s.content(s.get(s.session(consumed), "/admin/login")), alerted("danger", "admin.suspended"))
}

func (s *AdminAuthFlowTestSuite) TestUnknownEmailIsNotAutoRegistered() {
	raw, err := s.auth.RequestMagicLink("nobody@saas.test")
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/login", res.Headers().Get("Location"))

	follow := s.get(s.session(res), "/admin/login")
	s.Contains(s.content(follow), alerted("danger", "admin.invalid_link"))

	count, err := facades.Orm().Query().Model(&models.Admin{}).Count()
	s.Nil(err)
	s.Equal(int64(0), count)
}

func (s *AdminAuthFlowTestSuite) admin(name, email string) *models.Admin {
	admin := &models.Admin{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

func (s *AdminAuthFlowTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *AdminAuthFlowTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *AdminAuthFlowTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
