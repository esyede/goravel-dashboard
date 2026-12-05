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
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AdminUserDetailTestSuite struct {
	tests.FeatureSuite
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
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	user := s.User("Budi", "budi@example.com")
	team, err := services.NewTeamService().CreateTeam(user, "Acme")
	s.Nil(err)

	actorID := user.ID
	s.Nil(facades.Orm().Query().Create(&models.ActivityLog{
		ActorType: "user", ActorID: &actorID, Action: "auth.login",
		SubjectType: "user", SubjectID: &actorID,
	}))

	body := s.Content(s.Get(cookie, s.path(user.ID)))
	s.Contains(body, "budi@example.com")
	s.Contains(body, fmt.Sprintf(`<a href="/admin/teams/%d">Acme</a>`, team.ID))
	s.Contains(body, `label-primary">Owner`)
	s.Contains(body, `fa fa-check text-success`)
	s.Contains(body, `data-action="auth.login"`)
	s.NotZero(team.ID)
}

// The user's trail is a table (one line per entry, no timeline), paged in
// the database: what they did and what was done to their account only.
func (s *AdminUserDetailTestSuite) TestActivityIsAPagedTable() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")
	user := s.User("Budi", "budi@example.com")
	other := s.User("Citra", "citra@example.com")
	for i := 0; i < 12; i++ {
		s.Nil(facades.Orm().Query().Create(&models.ActivityLog{ActorType: "user", ActorID: &user.ID, Action: "auth.login"}))
	}
	s.Nil(facades.Orm().Query().Create(&models.ActivityLog{ActorType: "admin", Action: "admin.user_suspended", SubjectType: "user", SubjectID: &user.ID}))
	s.Nil(facades.Orm().Query().Create(&models.ActivityLog{ActorType: "user", ActorID: &other.ID, Action: "team.create"}))
	total, err := facades.Orm().Query().Table("activity_logs").
		Where("(actor_type = 'user' AND actor_id = ?) OR (subject_type = 'user' AND subject_id = ?)", user.ID, user.ID).Count()
	s.Nil(err)
	s.GreaterOrEqual(total, int64(13))

	first := s.Content(s.Get(cookie, s.path(user.ID)))
	s.Contains(first, `class="table table-hover activity-table"`)
	s.NotContains(first, `class="timeline"`)
	s.Equal(10, strings.Count(first, `<tr data-action=`))
	s.Contains(first, fmt.Sprintf(`data-total="%d"`, total))
	s.Contains(first, `<tr data-action="admin.user_suspended">`) // newest first
	s.NotContains(first, `data-action="team.create"`)

	last := s.Content(s.Get(cookie, s.path(user.ID)+"?page=2"))
	s.Equal(int(total)-10, strings.Count(last, `<tr data-action=`))
	s.Equal(int(total), strings.Count(s.Content(s.Get(cookie, s.path(user.ID)+"?per_page=25")), `<tr data-action=`))
}

func (s *AdminUserDetailTestSuite) TestEditSetsVerifiedAtOnAdminEmailChange() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	user := s.User("Budi", "budi@example.com")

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
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	s.User("Lain", "lain@example.com")
	user := s.User("Budi", "budi@example.com")

	form := url.Values{"name": {"Budi"}, "email": {"lain@example.com"}, "locale": {"en"}}.Encode()
	_, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(s.path(user.ID), strings.NewReader(form))
	s.Nil(err)

	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&user))
	s.Equal("budi@example.com", user.Email)
	s.Contains(s.Content(s.Get(cookie, s.path(user.ID))), flashed("auth.email_change.taken"))
}

func (s *AdminUserDetailTestSuite) TestSuspendRejectsSessionAndMagicLinkImmediately() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	user := s.User("Budi", "budi@example.com")
	auth := services.NewAuthService()
	raw, err := auth.RequestMagicLink("budi@example.com")
	s.Nil(err)

	// Existing member session before the suspension.
	login, err := s.Http(s.T()).Post("/login/magic/"+raw, nil)
	s.Nil(err)
	member := s.session(login)

	res, err := s.Http(s.T()).WithCookie(cookie).Post(s.path(user.ID)+"/suspend", nil)
	s.Nil(err)
	res.AssertFound()

	// Live session rejected on the very next request (I9).
	blocked := s.Get(member, "/dashboard")
	blocked.AssertFound()
	s.Equal("/login", blocked.Headers().Get("Location"))

	// Outstanding tokens are revoked (I9).
	count, err := facades.Orm().Query().Model(&models.AuthToken{}).Where("email", "budi@example.com").WhereNull("used_at").Count()
	s.Nil(err)
	s.Equal(int64(0), count)

	// And a fresh magic link is refused too.
	raw2, err := auth.RequestMagicLink("budi@example.com")
	s.Nil(err)
	refused, err := s.Http(s.T()).Post("/login/magic/"+raw2, nil)
	s.Nil(err)
	refused.AssertFound()
	s.Contains(s.Content(s.Get(s.session(refused), "/login")), alerted("danger", "auth.suspended"))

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
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	user := s.User("Budi", "budi@example.com")
	_, err := services.NewTeamService().CreateTeam(user, "Acme")
	s.Nil(err)

	res, err := s.Http(s.T()).WithCookie(cookie).Delete(s.path(user.ID), nil)
	s.Nil(err)
	res.AssertFound()

	// Still there, with the explanatory flash (I9).
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&user))
	s.Contains(s.Content(s.Get(cookie, s.path(user.ID))), flashed("admin.users.delete_owns_teams"))
}

func (s *AdminUserDetailTestSuite) TestDeleteWorksOtherwiseAndAnonymizesActivity() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	user := s.User("Budi", "budi@example.com")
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

	follow := s.Get(cookie, "/admin/users")
	s.Contains(s.Content(follow), flashed("admin.users.deleted"))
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

func (s *AdminUserDetailTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}
