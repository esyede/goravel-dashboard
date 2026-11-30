package feature

import (
	"fmt"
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

type ImpersonationTestSuite struct {
	suite.Suite
	tests.TestCase
	auth *services.AdminAuthService
}

func TestImpersonationTestSuite(t *testing.T) {
	suite.Run(t, new(ImpersonationTestSuite))
}

func (s *ImpersonationTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAdminAuthService()
}

func (s *ImpersonationTestSuite) TestImpersonateSwapsSessionAndExitRestores() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")
	user := s.user("Budi", "budi@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Post(fmt.Sprintf("/admin/users/%d/impersonate", user.ID), nil)
	s.Nil(err)
	res.AssertFound()
	s.Equal("/dashboard", res.Headers().Get("Location"))
	cookie = s.session(res)

	// Now acting as the user: shared props show the user and the banner block (§4.4).
	body := s.content(s.get(cookie, "/settings/profile"))
	s.Contains(body, "budi@example.com")
	s.Contains(body, `data-impersonation`)
	s.Contains(body, "(via Root)")
	s.NotContains(body, `"admin":{`)

	// The panel is unreachable while impersonating (I10).
	panel := s.get(cookie, "/admin/dashboard")
	panel.AssertFound()
	s.Equal("/admin/login", panel.Headers().Get("Location"))

	// Exit restores the admin session.
	exit, err := s.Http(s.T()).WithCookie(cookie).Post("/impersonation/exit", nil)
	s.Nil(err)
	exit.AssertFound()
	s.Equal("/admin/dashboard", exit.Headers().Get("Location"))
	cookie = s.session(exit)

	restored := s.content(s.get(cookie, "/admin/dashboard"))
	s.Contains(restored, "admin@saas.test")

	s.assertActivity("impersonation.start", user.ID)
	s.assertActivity("impersonation.stop", user.ID)
}

func (s *ImpersonationTestSuite) TestWritesDuringImpersonationLoggedAsAdmin() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")
	user := s.user("Budi", "budi@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Post(fmt.Sprintf("/admin/users/%d/impersonate", user.ID), nil)
	s.Nil(err)
	cookie = s.session(res)

	// A member write while impersonating (I10).
	_, err = s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/teams", strings.NewReader("name=Impersonated Team"))
	s.Nil(err)

	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "impersonation.write").FirstOrFail(&row))
	s.Equal("admin", row.ActorType)
	s.NotZero(row.ActorID)
	s.Contains(string(row.Properties), "/teams")
}

func (s *ImpersonationTestSuite) TestSuspendedUserCannotBeImpersonated() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")
	user := s.user("Budi", "budi@example.com")
	user.SuspendedAt = carbon.NewDateTime(carbon.Now())
	s.Nil(facades.Orm().Query().Save(user))

	res, err := s.Http(s.T()).WithCookie(cookie).Post(fmt.Sprintf("/admin/users/%d/impersonate", user.ID), nil)
	s.Nil(err)
	res.AssertFound()
	s.Equal(fmt.Sprintf("/admin/users/%d", user.ID), res.Headers().Get("Location"))

	// Session unchanged: still the admin.
	body := s.content(s.get(s.session(res), "/admin/dashboard"))
	s.Contains(body, "admin@saas.test")
	s.Contains(body, `data-message="Suspended users cannot be impersonated."`)

	count, err := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", "impersonation.start").Count()
	s.Nil(err)
	s.Equal(int64(0), count)
}

func (s *ImpersonationTestSuite) TestExitWithoutImpersonationIsANoop() {
	user := s.user("Budi", "budi@example.com")
	raw, err := services.NewAuthService().RequestMagicLink("budi@example.com")
	s.Nil(err)
	login, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	member := s.session(login)

	res, err := s.Http(s.T()).WithCookie(member).Post("/impersonation/exit", nil)
	s.Nil(err)
	res.AssertFound()
	s.Equal("/", res.Headers().Get("Location"))

	// Still the member.
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&user))
	body := s.content(s.get(s.session(res), "/settings/profile"))
	s.Contains(body, "budi@example.com")
}

func (s *ImpersonationTestSuite) assertActivity(action string, userID uint) {
	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", action).Where("subject_id", userID).FirstOrFail(&row))
	s.Equal("admin", row.ActorType)
	s.NotZero(row.ActorID)
}

func (s *ImpersonationTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *ImpersonationTestSuite) admin(name, email string) *models.Admin {
	admin := &models.Admin{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

func (s *ImpersonationTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.session(res)
}

func (s *ImpersonationTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *ImpersonationTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *ImpersonationTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
