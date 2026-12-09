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
	tests.FeatureSuite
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
	admin := s.Admin("Root", "admin@saas.test")

	raw, err := s.auth.RequestMagicLink("admin@saas.test")
	s.Nil(err)

	res, err := s.Http(s.T()).Post("/admin/login/magic/"+raw, nil)
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/dashboard", res.Headers().Get("Location"))

	cookie := s.session(res)

	dashboard := s.Get(cookie, "/admin/dashboard")
	dashboard.AssertOk()
	s.Contains(s.Content(dashboard), `data-stat="total_users"`)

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
	var signedOut models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "admin.logout").FirstOrFail(&signedOut))
	s.Equal("admin", signedOut.ActorType)
	s.Equal(admin.ID, *signedOut.ActorID)

	// The panel is gone for the logged-out session.
	after := s.Get(cookie, "/admin/dashboard")
	after.AssertFound()
	s.Equal("/admin/login", after.Headers().Get("Location"))
}

func (s *AdminAuthFlowTestSuite) TestMagicLinkPOSTCreatesToken() {
	admin := s.Admin("Root", "admin@saas.test")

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

	follow := s.Get(s.session(res), "/admin/login")
	s.Contains(s.Content(follow), alerted("success", "admin.magic_link_sent"))
}

// The admin login buckets come from Login protection.
func (s *AdminAuthFlowTestSuite) TestLoginLimitsFollowLoginProtection() {
	s.Admin("Root", "limits@saas.test")
	s.Empty(services.NewSettingsService().Update(map[string]string{"login.admin_email_ip_10m": "2"}))
	request := func() testinghttp.Response {
		form := url.Values{"email": {"limits@saas.test"}}.Encode()
		res, err := s.Http(s.T()).WithHeader("Content-Type", "application/x-www-form-urlencoded").
			Post("/admin/login/magic-link", strings.NewReader(form))
		s.Require().Nil(err)
		return res
	}
	for range 2 {
		res := request()
		res.AssertFound()
		s.Equal("/admin/login", res.Headers().Get("Location"))
	}
	request().AssertTooManyRequests()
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
	login, err := s.Http(s.T()).Post("/login/magic/"+raw, nil)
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
	admin := s.Admin("Root", "admin@saas.test")
	raw, err := s.auth.RequestMagicLink("admin@saas.test")
	s.Nil(err)

	// Suspension applies immediately: the guard reloads every request (I9).
	res, err := s.Http(s.T()).Post("/admin/login/magic/"+raw, nil)
	s.Nil(err)
	cookie := s.session(res)

	admin.SuspendedAt = carbon.NewDateTime(carbon.Now())
	s.Nil(facades.Orm().Query().Save(admin))

	blocked := s.Get(cookie, "/admin/dashboard")
	blocked.AssertFound()
	s.Equal("/admin/login", blocked.Headers().Get("Location"))
	// Invalidate rotates the session id: the browser carries the new cookie.
	follow := s.Get(s.session(blocked), "/admin/login")
	s.Contains(s.Content(follow), alerted("danger", "admin.suspended"))

	// And a suspended admin cannot consume a magic link either (I9).
	second, err := s.auth.RequestMagicLink("admin@saas.test")
	s.Nil(err)
	consumed, err := s.Http(s.T()).Post("/admin/login/magic/"+second, nil)
	s.Nil(err)
	consumed.AssertFound()
	s.Equal("/admin/login", consumed.Headers().Get("Location"))
	s.Contains(s.Content(s.Get(s.session(consumed), "/admin/login")), alerted("danger", "admin.suspended"))
}

func (s *AdminAuthFlowTestSuite) TestUnknownEmailIsNotAutoRegistered() {
	// No admin, no link: nothing is stored or mailed to the address.
	raw, err := s.auth.RequestMagicLink("nobody@saas.test")
	s.Nil(err)
	s.Empty(raw)
	tokens, err := facades.Orm().Query().Model(&models.AdminAuthToken{}).Count()
	s.Nil(err)
	s.Zero(tokens)

	// A made-up link is refused.
	res, err := s.Http(s.T()).Post("/admin/login/magic/deadbeef", nil)
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/login", res.Headers().Get("Location"))

	follow := s.Get(s.session(res), "/admin/login")
	s.Contains(s.Content(follow), alerted("danger", "admin.invalid_link"))

	count, err := facades.Orm().Query().Model(&models.Admin{}).Count()
	s.Nil(err)
	s.Equal(int64(0), count)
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
