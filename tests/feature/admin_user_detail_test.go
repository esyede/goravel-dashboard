package feature

import (
	"encoding/json"
	"fmt"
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

type AdminUserDetailTestSuite struct {
	suite.Suite
	tests.TestCase
	auth *services.AdminAuthService
}

func TestAdminUserDetailTestSuite(t *testing.T) {
	suite.Run(t, new(AdminUserDetailTestSuite))
}

func (s *AdminUserDetailTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAdminAuthService()
}

func (s *AdminUserDetailTestSuite) TestShowRendersProfileMembershipsActivity() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	user := s.user("Budi", "budi@example.com")
	team, err := services.NewTeamService().CreateTeam(user, "Acme")
	s.Nil(err)

	actorID := user.ID
	s.Nil(facades.Orm().Query().Create(&models.ActivityLog{
		ActorType: "user", ActorID: &actorID, Action: "auth.login",
		SubjectType: "user", SubjectID: &actorID,
	}))

	body := s.content(s.get(cookie, s.path(user.ID)))
	s.Contains(body, "budi@example.com")
	s.Contains(body, fmt.Sprintf(`<a href="/admin/teams/%d">Acme</a>`, team.ID))
	s.Contains(body, `label-primary">Owner`)
	s.Contains(body, `fa fa-check text-success`)
	s.Contains(body, `data-action="auth.login"`)
	s.NotZero(team.ID)
}

func (s *AdminUserDetailTestSuite) TestEditSetsVerifiedAtOnAdminEmailChange() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	user := s.user("Budi", "budi@example.com")

	form := url.Values{"name": {"Budi Baru"}, "email": {"baru@example.com"}, "locale": {"id"}}.Encode()
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(s.path(user.ID), strings.NewReader(form))
	s.Nil(err)
	res.AssertFound()
	s.Equal(s.path(user.ID), res.Headers().Get("Location"))

	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&user))
	s.Equal("Budi Baru", user.Name)
	s.Equal("baru@example.com", user.Email)
	s.Equal("id", user.Locale)
	s.NotNil(user.EmailVerifiedAt)

	s.assertActivity(user.ID, "admin.user_edited")
}

func (s *AdminUserDetailTestSuite) TestEditRejectsTakenEmail() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	s.user("Lain", "lain@example.com")
	user := s.user("Budi", "budi@example.com")

	form := url.Values{"name": {"Budi"}, "email": {"lain@example.com"}, "locale": {"en"}}.Encode()
	_, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(s.path(user.ID), strings.NewReader(form))
	s.Nil(err)

	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&user))
	s.Equal("budi@example.com", user.Email)
	s.Contains(s.content(s.get(cookie, s.path(user.ID))), flashed("auth.email_change.taken"))
}

func (s *AdminUserDetailTestSuite) TestSuspendRejectsSessionAndMagicLinkImmediately() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	user := s.user("Budi", "budi@example.com")
	auth := services.NewAuthService()
	raw, err := auth.RequestMagicLink("budi@example.com")
	s.Nil(err)

	// Existing member session before the suspension.
	login, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	member := s.session(login)

	res, err := s.Http(s.T()).WithCookie(cookie).Post(s.path(user.ID)+"/suspend", nil)
	s.Nil(err)
	res.AssertFound()

	// Live session rejected on the very next request (I9).
	blocked := s.get(member, "/dashboard")
	blocked.AssertFound()
	s.Equal("/login", blocked.Headers().Get("Location"))

	// Outstanding tokens are revoked (I9).
	count, err := facades.Orm().Query().Model(&models.AuthToken{}).Where("email", "budi@example.com").WhereNull("used_at").Count()
	s.Nil(err)
	s.Equal(int64(0), count)

	// And a fresh magic link is refused too.
	raw2, err := auth.RequestMagicLink("budi@example.com")
	s.Nil(err)
	refused, err := s.Http(s.T()).Get("/login/magic/" + raw2)
	s.Nil(err)
	refused.AssertFound()
	s.Contains(s.content(s.get(s.session(refused), "/login")), alerted("danger", "auth.suspended"))

	s.assertActivity(user.ID, "admin.user_suspended")

	// Unsuspend restores access.
	uns, err := s.Http(s.T()).WithCookie(cookie).Post(s.path(user.ID)+"/unsuspend", nil)
	s.Nil(err)
	uns.AssertFound()
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&user))
	s.Nil(user.SuspendedAt)
	s.assertActivity(user.ID, "admin.user_unsuspended")
}

func (s *AdminUserDetailTestSuite) TestDeleteBlockedForTeamOwners() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	user := s.user("Budi", "budi@example.com")
	_, err := services.NewTeamService().CreateTeam(user, "Acme")
	s.Nil(err)

	res, err := s.Http(s.T()).WithCookie(cookie).Delete(s.path(user.ID), nil)
	s.Nil(err)
	res.AssertFound()

	// Still there, with the explanatory flash (I9).
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&user))
	s.Contains(s.content(s.get(cookie, s.path(user.ID))), flashed("admin.users.delete_owns_teams"))
}

func (s *AdminUserDetailTestSuite) TestDeleteWorksOtherwiseAndAnonymizesActivity() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	user := s.user("Budi", "budi@example.com")
	actorID := user.ID
	s.Nil(facades.Orm().Query().Create(&models.ActivityLog{
		ActorType: "user", ActorID: &actorID, Action: "auth.login",
		SubjectType: "user", SubjectID: &actorID,
		Properties: `{"keep": true}`,
	}))

	res, err := s.Http(s.T()).WithCookie(cookie).Delete(s.path(user.ID), nil)
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/users", res.Headers().Get("Location"))

	count, err := facades.Orm().Query().Model(&models.User{}).Where("id", user.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), count)

	// Activity rows survive anonymized (I17).
	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "auth.login").FirstOrFail(&row))
	s.Equal("system", row.ActorType)
	s.Nil(row.ActorID)
	var props map[string]any
	s.Nil(json.Unmarshal([]byte(row.Properties), &props))
	s.Equal(true, props["anonymized"])

	follow := s.get(cookie, "/admin/users")
	s.Contains(s.content(follow), flashed("admin.users.deleted"))
}

// assertActivity checks the latest activity row for the given action (M7-2).
func (s *AdminUserDetailTestSuite) assertActivity(userID uint, action string) {
	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", action).Where("subject_id", userID).FirstOrFail(&row))
	s.Equal("admin", row.ActorType)
	s.Require().NotNil(row.ActorID)
	s.NotZero(*row.ActorID)
}

func (s *AdminUserDetailTestSuite) path(userID uint) string {
	return fmt.Sprintf("/admin/users/%d", userID)
}

func (s *AdminUserDetailTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *AdminUserDetailTestSuite) admin(name, email string) *models.Admin {
	admin := &models.Admin{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

func (s *AdminUserDetailTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *AdminUserDetailTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *AdminUserDetailTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *AdminUserDetailTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
