package feature

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AdminManagementTestSuite struct {
	suite.Suite
	tests.TestCase
	auth   *services.AdminAuthService
	admins *services.AdminService
}

func TestAdminManagementTestSuite(t *testing.T) {
	suite.Run(t, new(AdminManagementTestSuite))
}

func (s *AdminManagementTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAdminAuthService()
	s.admins = services.NewAdminService()
}

func (s *AdminManagementTestSuite) TestCreateAdminCanLogInByEmail() {
	root := s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	form := url.Values{"name": {"Operator"}, "email": {"ops@saas.test"}}.Encode()
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/admin/admins", strings.NewReader(form))
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/admins", res.Headers().Get("Location"))

	var created models.Admin
	s.Nil(facades.Orm().Query().Where("email", "ops@saas.test").FirstOrFail(&created))
	s.Equal("Operator", created.Name)

	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "admin.admin_created").FirstOrFail(&row))
	s.Equal("admin", row.ActorType)
	s.Require().NotNil(row.SubjectID)
	s.Equal(created.ID, *row.SubjectID)

	// Acceptance: the new admin logs in via the emailed magic link (D8).
	raw, err := s.auth.RequestMagicLink("ops@saas.test")
	s.Nil(err)
	login, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	login.AssertFound()
	s.Equal("/admin/dashboard", login.Headers().Get("Location"))

	follow := s.content(s.get(cookie, "/admin/admins"))
	s.Contains(follow, `"admin.admins.created"`)
	s.Contains(follow, "Operator")
	s.NotZero(root.ID)
}

func (s *AdminManagementTestSuite) TestEditAdmin() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	target := s.admin("Operator", "ops@saas.test")

	form := url.Values{"name": {"Ops Baru"}, "email": {"ops2@saas.test"}}.Encode()
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch("/admin/admins/"+id(target.ID), strings.NewReader(form))
	s.Nil(err)
	res.AssertFound()

	var fresh models.Admin
	s.Nil(facades.Orm().Query().Where("id", target.ID).FirstOrFail(&fresh))
	s.Equal("Ops Baru", fresh.Name)
	s.Equal("ops2@saas.test", fresh.Email)
}

// Acceptance M9-3: last-admin protection + self-deactivation guard.
func (s *AdminManagementTestSuite) TestDeactivateGuardRails() {
	root := s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	// Sole active admin cannot be deactivated.
	res, err := s.Http(s.T()).WithCookie(cookie).Post("/admin/admins/"+id(root.ID)+"/deactivate", nil)
	s.Nil(err)
	res.AssertFound()
	s.Contains(s.content(s.get(cookie, "/admin/admins")), `"admin.admins.last_active"`)

	var freshRoot models.Admin
	s.Nil(facades.Orm().Query().Where("id", root.ID).FirstOrFail(&freshRoot))
	s.Nil(freshRoot.SuspendedAt)

	// With a second admin, self-deactivation is still refused.
	other := s.admin("Operator", "ops@saas.test")
	res, err = s.Http(s.T()).WithCookie(cookie).Post("/admin/admins/"+id(root.ID)+"/deactivate", nil)
	s.Nil(err)
	res.AssertFound()
	s.Contains(s.content(s.get(cookie, "/admin/admins")), `"admin.admins.self_deactivate"`)

	// Deactivating the other admin works (and logs it).
	res, err = s.Http(s.T()).WithCookie(cookie).Post("/admin/admins/"+id(other.ID)+"/deactivate", nil)
	s.Nil(err)
	res.AssertFound()

	var freshOther models.Admin
	s.Nil(facades.Orm().Query().Where("id", other.ID).FirstOrFail(&freshOther))
	s.NotNil(freshOther.SuspendedAt)

	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "admin.admin_deactivated").FirstOrFail(&row))

	// I9: the deactivated admin's magic link is refused.
	raw, err := s.auth.RequestMagicLink("ops@saas.test")
	s.Nil(err)
	refused, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	refused.AssertFound()
	s.Contains(s.content(s.get(s.session(refused), "/admin/login")), `"admin.suspended"`)
}

// Edit can reactivate a deactivated admin through the same PATCH route.
func (s *AdminManagementTestSuite) TestEditReactivatesAdmin() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	target := s.admin("Operator", "ops@saas.test")
	s.Nil(s.admins.Deactivate(s.findByEmail("admin@saas.test"), target))

	form := url.Values{"name": {"Operator"}, "email": {"ops@saas.test"}, "active": {"true"}}.Encode()
	_, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch("/admin/admins/"+id(target.ID), strings.NewReader(form))
	s.Nil(err)

	var fresh models.Admin
	s.Nil(facades.Orm().Query().Where("id", target.ID).FirstOrFail(&fresh))
	s.Nil(fresh.SuspendedAt)

	// The edit and the reactivation are both audited (M8-1).
	for _, action := range []string{"admin.admin_updated", "admin.admin_reactivated"} {
		var log models.ActivityLog
		s.Nil(facades.Orm().Query().Where("action", action).Where("subject_id", target.ID).FirstOrFail(&log), action)
	}
}

func (s *AdminManagementTestSuite) findByEmail(email string) *models.Admin {
	var admin models.Admin
	s.Nil(facades.Orm().Query().Where("email", email).FirstOrFail(&admin))

	return &admin
}

func id(value uint) string {
	return strconv.FormatUint(uint64(value), 10)
}

func (s *AdminManagementTestSuite) admin(name, email string) *models.Admin {
	admin := &models.Admin{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

func (s *AdminManagementTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.session(res)
}

func (s *AdminManagementTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *AdminManagementTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *AdminManagementTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
