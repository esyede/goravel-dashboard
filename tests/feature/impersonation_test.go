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
	tests.FeatureSuite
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
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")
	user := s.User("Budi", "budi@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Post(fmt.Sprintf("/admin/users/%d/impersonate", user.ID), nil)
	s.Nil(err)
	res.AssertFound()
	s.Equal("/dashboard", res.Headers().Get("Location"))
	cookie = s.session(res)

	// Now acting as the user: shared props show the user and the banner block (§4.4).
	body := s.Content(s.Get(cookie, "/settings/profile"))
	s.Contains(body, "budi@example.com")
	s.Contains(body, `data-impersonation`)
	s.Contains(body, "(via Root)")
	s.NotContains(body, `"admin":{`)

	// The panel is unreachable while impersonating (I10).
	panel := s.Get(cookie, "/admin/dashboard")
	panel.AssertFound()
	s.Equal("/admin/login", panel.Headers().Get("Location"))

	// Exit restores the admin session.
	exit, err := s.Http(s.T()).WithCookie(cookie).Post("/impersonation/exit", nil)
	s.Nil(err)
	exit.AssertFound()
	s.Equal("/admin/dashboard", exit.Headers().Get("Location"))
	cookie = s.session(exit)

	restored := s.Content(s.Get(cookie, "/admin/dashboard"))
	s.Contains(restored, "admin@saas.test")

	s.assertActivity("impersonation.start", user.ID)
	s.assertActivity("impersonation.stop", user.ID)
}

func (s *ImpersonationTestSuite) TestWritesDuringImpersonationLoggedAsAdmin() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")
	user := s.User("Budi", "budi@example.com")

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

// The user's sign-in factors stay theirs: an impersonating admin cannot
// enrol their own authenticator (and so read the recovery codes) or touch
// the user's passkeys.
func (s *ImpersonationTestSuite) TestImpersonationCannotChangeSignInFactors() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")
	user := s.User("Budi", "budi@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Post(fmt.Sprintf("/admin/users/%d/impersonate", user.ID), nil)
	s.Nil(err)
	cookie = s.session(res)

	for _, path := range []string{"/settings/two-factor/enable", "/settings/two-factor/recovery-codes", "/settings/two-factor/passkeys/1/delete"} {
		blocked, err := s.Http(s.T()).WithCookie(cookie).Post(path, nil)
		s.Nil(err)
		blocked.AssertFound()
		s.Equal("/settings/two-factor", blocked.Headers().Get("Location"), path)
	}

	var reloaded models.User
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&reloaded))
	s.Nil(reloaded.TOTPConfirmedAt)
}

// API tokens outlive the impersonation and act as the user, and the account
// is the user's to delete: an admin viewing as them can do neither (I10).
func (s *ImpersonationTestSuite) TestImpersonationCannotMintTokensOrDeleteTheAccount() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")
	user := s.User("Budi", "budi@example.com")
	team, err := services.NewTeamService().CreateTeam(user, "Acme Inc")
	s.Nil(err)

	res, err := s.Http(s.T()).WithCookie(cookie).Post(fmt.Sprintf("/admin/users/%d/impersonate", user.ID), nil)
	s.Nil(err)
	cookie = s.session(res)

	page := fmt.Sprintf("/teams/%d/settings/api", team.ID)
	minted := s.PostForm(cookie, page, "name=backdoor")
	minted.AssertFound()
	s.Equal(page, minted.Headers().Get("Location"))
	count, err := facades.Orm().Query().Model(&models.ApiToken{}).Count()
	s.Nil(err)
	s.Zero(count)

	deleted, err := s.Http(s.T()).WithCookie(cookie).WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Delete("/settings/profile", strings.NewReader("confirm=DELETE"))
	s.Nil(err)
	deleted.AssertFound()
	s.Equal("/settings/profile", deleted.Headers().Get("Location"))
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&models.User{}))
}

func (s *ImpersonationTestSuite) TestSuspendedUserCannotBeImpersonated() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")
	user := s.User("Budi", "budi@example.com")
	user.SuspendedAt = carbon.NewDateTime(carbon.Now())
	s.Nil(facades.Orm().Query().Save(user))

	res, err := s.Http(s.T()).WithCookie(cookie).Post(fmt.Sprintf("/admin/users/%d/impersonate", user.ID), nil)
	s.Nil(err)
	res.AssertFound()
	s.Equal(fmt.Sprintf("/admin/users/%d", user.ID), res.Headers().Get("Location"))

	// Session unchanged: still the admin.
	body := s.Content(s.Get(s.session(res), "/admin/dashboard"))
	s.Contains(body, "admin@saas.test")
	s.Contains(body, `data-message="Suspended users cannot be impersonated."`)

	count, err := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", "impersonation.start").Count()
	s.Nil(err)
	s.Equal(int64(0), count)
}

func (s *ImpersonationTestSuite) TestExitWithoutImpersonationIsANoop() {
	user := s.User("Budi", "budi@example.com")
	raw, err := services.NewAuthService().RequestMagicLink("budi@example.com")
	s.Nil(err)
	login, err := s.Http(s.T()).Post("/login/magic/"+raw, nil)
	s.Nil(err)
	member := s.session(login)

	res, err := s.Http(s.T()).WithCookie(member).Post("/impersonation/exit", nil)
	s.Nil(err)
	res.AssertFound()
	s.Equal("/", res.Headers().Get("Location"))

	// Still the member.
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&user))
	body := s.Content(s.Get(s.session(res), "/settings/profile"))
	s.Contains(body, "budi@example.com")
}

func (s *ImpersonationTestSuite) assertActivity(action string, userID uint) {
	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", action).Where("subject_id", userID).FirstOrFail(&row))
	s.Equal("admin", row.ActorType)
	s.NotZero(row.ActorID)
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
