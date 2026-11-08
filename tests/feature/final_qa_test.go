package feature

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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

type FinalQATestSuite struct {
	suite.Suite
	tests.TestCase
	auth     *services.AuthService
	admins   *services.AdminAuthService
	teams    *services.TeamService
	projects *services.ProjectService
	tokens   *services.ApiTokenService
}

func TestFinalQATestSuite(t *testing.T) {
	suite.Run(t, new(FinalQATestSuite))
}

func (s *FinalQATestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.admins = services.NewAdminAuthService()
	s.teams = services.NewTeamService()
	s.projects = services.NewProjectService()
	s.tokens = services.NewApiTokenService()
}

// M15-1: every §6 web route clicks through with seeded data (mirror of the
// admin QA gate for the member app).
func (s *FinalQATestSuite) TestEveryWebRouteClicksThrough() {
	s.enableTwoFactorFeature()
	owner := s.user("Budi", "budi@example.com")
	member := s.user("Citra", "citra@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: team.ID, UserID: member.ID,
		Permissions: services.PermissionsJSON(services.DefaultPermissions()),
	}))

	invitation := s.invitation(team, owner, "baru@example.com")
	notification := s.notification(owner)
	project, err := s.projects.Create(owner, team, "Website", "Site")
	s.Nil(err)
	_, token, err := s.tokens.Create(owner, team, "CI", nil)
	s.Nil(err)

	base := fmt.Sprintf("/teams/%d", team.ID)

	// Guest surface.
	s.get(nil, "/").AssertFound()
	s.get(nil, "/login").AssertOk()
	s.post(nil, "/login/magic-link", "email=budi%40example.com").AssertFound()
	s.get(nil, "/terms").AssertOk()
	s.get(nil, "/privacy").AssertOk()
	unknown := s.get(nil, "/invitations/unknown-token")
	unknown.AssertFound()
	s.Equal("/", unknown.Headers().Get("Location"))
	s.get(nil, "/login/2fa").AssertFound()

	res, err := s.Http(s.T()).Get("/locale/id")
	s.Nil(err)
	res.AssertFound()

	// Member surface, in dependency order.
	cookie := s.login("budi@example.com")

	s.get(cookie, "/dashboard").AssertFound()
	s.get(cookie, "/teams/create").AssertOk()
	s.post(cookie, "/teams", "name=Side").AssertFound()
	s.get(cookie, base+"/dashboard").AssertOk()
	s.get(cookie, base+"/settings/general").AssertOk()
	s.get(cookie, base+"/settings/api").AssertOk()
	s.post(cookie, base+"/settings/api", "name=Smoke&expires_at=").AssertFound()
	s.del(cookie, fmt.Sprintf("%s/settings/api/%d", base, token.ID)).AssertFound()
	s.get(cookie, base+"/settings/members").AssertOk()
	s.patch(cookie, base, "name=Acme Inc").AssertFound()
	s.patch(cookie, fmt.Sprintf("%s/members/%d", base, member.ID), "manage_projects=1&manage_members=1").AssertFound()
	s.post(cookie, base+"/invitations", "email=duo%40example.com&manage_projects=1").AssertFound()
	s.post(cookie, fmt.Sprintf("%s/invitations/%d/resend", base, invitation.ID), "").AssertFound()
	s.del(cookie, fmt.Sprintf("%s/invitations/%d", base, invitation.ID)).AssertFound()
	s.del(cookie, fmt.Sprintf("%s/members/%d", base, member.ID)).AssertFound()

	s.get(cookie, base+"/projects").AssertOk()
	s.get(cookie, base+"/projects/create").AssertOk()
	s.post(cookie, base+"/projects/create", "name=App&description=Mobile").AssertFound()
	s.get(cookie, fmt.Sprintf("%s/projects/%d", base, project.ID)).AssertOk()
	s.get(cookie, fmt.Sprintf("%s/projects/%d/edit", base, project.ID)).AssertOk()
	s.patch(cookie, fmt.Sprintf("%s/projects/%d", base, project.ID), "name=Site2&description=Up").AssertFound()
	s.del(cookie, fmt.Sprintf("%s/projects/%d", base, project.ID)).AssertFound()

	s.get(cookie, "/settings/profile").AssertOk()
	s.patch(cookie, "/settings/profile", "name=Budi&locale=en").AssertFound()
	s.post(cookie, "/settings/email", "email=baru%40example.com").AssertFound()
	s.get(cookie, "/settings/export").AssertOk()
	s.get(cookie, "/settings/two-factor").AssertOk()
	s.post(cookie, "/settings/two-factor/enable", "").AssertFound()
	s.post(cookie, "/settings/two-factor/disable", "code=000000").AssertFound()
	s.post(cookie, "/settings/two-factor/recovery-codes", "").AssertFound()

	s.get(cookie, "/notifications").AssertOk()
	s.post(cookie, fmt.Sprintf("/notifications/%d/read", notification.ID), "").AssertFound()
	s.post(cookie, "/notifications/read-all", "").AssertFound()
	s.post(cookie, "/impersonation/exit", "").AssertFound()
	s.post(cookie, "/onboarding", "name=Budi&locale=en&terms=1").AssertFound()

	// Owner-only team deletion, then self-service account deletion (§6 tail).
	s.del(cookie, base).AssertFound()
	s.del(cookie, "/settings/profile", "confirm=DELETE").AssertFound()
	s.post(cookie, "/logout", "").AssertFound()
}

// M15-1: every §6 API route answers through a real token.
func (s *FinalQATestSuite) TestEveryAPIRouteClicksThrough() {
	owner := s.user("Budi", "budi@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	project, err := s.projects.Create(owner, team, "Website", "Site")
	s.Nil(err)

	raw, _, err := s.tokens.Create(owner, team, "QA", nil)
	s.Nil(err)
	bearer := "Bearer " + raw

	s.api(bearer, "GET", "/api/v1/me", "").AssertOk()
	s.api(bearer, "GET", fmt.Sprintf("/api/v1/teams/%d", team.ID), "").AssertOk()
	s.api(bearer, "GET", fmt.Sprintf("/api/v1/teams/%d/members", team.ID), "").AssertOk()
	s.api(bearer, "GET", fmt.Sprintf("/api/v1/teams/%d/projects", team.ID), "").AssertOk()
	s.api(bearer, "POST", fmt.Sprintf("/api/v1/teams/%d/projects", team.ID), `{"name":"App"}`).AssertCreated()
	s.api(bearer, "GET", fmt.Sprintf("/api/v1/teams/%d/projects/%d", team.ID, project.ID), "").AssertOk()
	s.api(bearer, "PATCH", fmt.Sprintf("/api/v1/teams/%d/projects/%d", team.ID, project.ID), `{"name":"Site2"}`).AssertOk()
	s.api(bearer, "DELETE", fmt.Sprintf("/api/v1/teams/%d/projects/%d", team.ID, project.ID), "").AssertNoContent()
}

// M15-1 security spot-checks.
func (s *FinalQATestSuite) TestSecuritySpotChecks() {
	owner := s.user("Budi", "budi@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	raw, _, err := s.tokens.Create(owner, team, "CI", nil)
	s.Nil(err)

	cookie := s.login("budi@example.com")

	// Secrets never reach the log files (M15 spot-check).
	s.get(cookie, fmt.Sprintf("/teams/%d/settings/api", team.ID)).AssertOk()
	s.api("Bearer "+raw, "GET", "/api/v1/me", "").AssertOk()
	for _, path := range s.logFiles() {
		raw, err := os.ReadFile(path)
		s.Nil(err)
		s.Nil(regexp.MustCompile(`sk_[0-9a-f]{64}`).Find(raw), path)
	}

	// Path traversal is rejected in the log viewer (I11).
	admin := s.admin()
	adminCookie := s.adminLogin()
	s.get(adminCookie, "/admin/logs/..%2F..%2Fgo.mod").AssertNotFound()
	s.get(adminCookie, "/admin/logs/%2Fetc%2Fpasswd").AssertNotFound()

	// A suspended user is rejected everywhere (I9).
	s.Nil(services.NewUserService().Suspend(owner))

	res := s.get(cookie, "/dashboard")
	res.AssertFound()
	s.Equal("/login", res.Headers().Get("Location"))

	s.api("Bearer "+raw, "GET", "/api/v1/me", "").AssertUnauthorized()

	magic, err := s.auth.RequestMagicLink("budi@example.com")
	s.Nil(err)
	consumed := s.mustGet(nil, "/login/magic/"+magic)
	consumed.AssertFound()
	s.Contains(s.content(s.get(s.session(consumed), "/login")), `"auth.suspended"`)

	// Suspended admins lose the panel too.
	_, err = facades.Orm().Query().Model(&models.Admin{}).Where("id", admin.ID).
		Update("suspended_at", carbon.NewDateTime(carbon.Now()))
	s.Nil(err)
	panel := s.get(adminCookie, "/admin/dashboard")
	panel.AssertFound()
	s.Equal("/admin/login", panel.Headers().Get("Location"))
}

// M15-1: permission flags are enforced server-side on every write route.
func (s *FinalQATestSuite) TestPermissionFlagsEnforcedOnWrites() {
	owner := s.user("Budi", "budi@example.com")
	member := s.user("Citra", "citra@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: team.ID, UserID: member.ID,
		Permissions: services.PermissionsJSON(services.Permissions{}),
	}))
	project, err := s.projects.Create(owner, team, "Website", "")
	s.Nil(err)

	cookie := s.login("citra@example.com")
	base := fmt.Sprintf("/teams/%d", team.ID)

	for _, write := range []struct{ method, uri, body string }{
		{"PATCH", base, "name=Nope"},
		{"DELETE", base, ""},
		{"POST", base + "/settings/api", "name=Nope"},
		{"POST", base + "/invitations", "email=x%40y.test&manage_projects=1"},
		{"PATCH", fmt.Sprintf("%s/members/%d", base, owner.ID), "manage_projects=1"},
		{"DELETE", fmt.Sprintf("%s/members/%d", base, owner.ID), ""},
		{"POST", base + "/projects/create", "name=Nope"},
		{"PATCH", fmt.Sprintf("%s/projects/%d", base, project.ID), "name=Nope"},
		{"DELETE", fmt.Sprintf("%s/projects/%d", base, project.ID), ""},
	} {
		res := s.send(cookie, write.method, write.uri, write.body)
		res.AssertFound()
		s.NotEqual("/login", res.Headers().Get("Location"), write.method+" "+write.uri)
	}

	// Nothing leaked through.
	var stored models.Project
	s.Nil(facades.Orm().Query().Where("id", project.ID).FirstOrFail(&stored))
	s.Equal("Website", stored.Name)

	count, err := facades.Orm().Query().Model(&models.TeamInvitation{}).Where("team_id", team.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), count)

	var storedTeam models.Team
	s.Nil(facades.Orm().Query().Where("id", team.ID).FirstOrFail(&storedTeam))
	s.Equal("Acme", storedTeam.Name)
}

func (s *FinalQATestSuite) logFiles() []string {
	matches, _ := filepath.Glob(filepath.Join(services.LogDir, "*.log"))

	return matches
}

func (s *FinalQATestSuite) admin() *models.Admin {
	admin := &models.Admin{Name: "Root", Email: "admin@saas.test", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

func (s *FinalQATestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *FinalQATestSuite) invitation(team *models.Team, by *models.User, email string) models.TeamInvitation {
	row := models.TeamInvitation{
		TeamID: team.ID, Email: email, InvitedBy: by.ID,
		Permissions: services.PermissionsJSON(services.DefaultPermissions()),
		TokenHash:   "qa-hash", ExpiresAt: carbon.NewDateTime(carbon.Now()),
	}
	s.Nil(facades.Orm().Query().Create(&row))

	return row
}

func (s *FinalQATestSuite) notification(user *models.User) models.Notification {
	row := models.Notification{UserID: user.ID, Type: "invite.received", Title: "t", Body: "b"}
	s.Nil(facades.Orm().Query().Create(&row))

	return row
}

func (s *FinalQATestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.session(res)
}

func (s *FinalQATestSuite) adminLogin() *http.Cookie {
	raw, err := s.admins.RequestMagicLink("admin@saas.test")
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.session(res)
}

func (s *FinalQATestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *FinalQATestSuite) mustGet(cookie *http.Cookie, uri string) testinghttp.Response {
	if cookie == nil {
		res, err := s.Http(s.T()).Get(uri)
		s.Nil(err)

		return res
	}

	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *FinalQATestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	request := s.Http(s.T())
	if cookie != nil {
		request = request.WithCookie(cookie)
	}

	res, err := request.Get(uri)
	s.Nil(err)

	return res
}

func (s *FinalQATestSuite) post(cookie *http.Cookie, uri, form string) testinghttp.Response {
	return s.send(cookie, "POST", uri, form)
}

func (s *FinalQATestSuite) patch(cookie *http.Cookie, uri, form string) testinghttp.Response {
	return s.send(cookie, "PATCH", uri, form)
}

func (s *FinalQATestSuite) del(cookie *http.Cookie, uri string, form ...string) testinghttp.Response {
	body := ""
	if len(form) > 0 {
		body = form[0]
	}

	return s.send(cookie, "DELETE", uri, body)
}

func (s *FinalQATestSuite) send(cookie *http.Cookie, method, uri, form string) testinghttp.Response {
	request := s.Http(s.T()).WithHeader("Content-Type", "application/x-www-form-urlencoded")
	if cookie != nil {
		request = request.WithCookie(cookie)
	}
	reader := strings.NewReader(form)

	var res testinghttp.Response
	var err error

	switch method {
	case "POST":
		res, err = request.Post(uri, reader)
	case "PATCH":
		res, err = request.Patch(uri, reader)
	case "DELETE":
		res, err = request.Delete(uri, reader)
	}

	s.Nil(err)

	return res
}

func (s *FinalQATestSuite) api(bearer, method, uri, body string) testinghttp.Response {
	request := s.Http(s.T()).WithHeader("Authorization", bearer)
	if body != "" {
		request = request.WithHeader("Content-Type", "application/json")
	}

	reader := strings.NewReader(body)

	var res testinghttp.Response
	var err error

	switch method {
	case "GET":
		res, err = request.Get(uri)
	case "POST":
		res, err = request.Post(uri, reader)
	case "PATCH":
		res, err = request.Patch(uri, reader)
	case "DELETE":
		res, err = request.Delete(uri, reader)
	}

	s.Nil(err)

	return res
}

func (s *FinalQATestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	return strings.ReplaceAll(body, `\/`, "/")
}

// M15-1: the admin routes added after the M9 QA gate click through as well.
func (s *FinalQATestSuite) TestEveryAdminRouteClicksThrough() {
	s.enableTwoFactorFeature()
	user := s.user("Budi", "budi@example.com")
	s.teamsMustCreate(user, "Acme")
	s.admin()
	cookie := s.adminLogin()

	template := models.EmailTemplate{Key: "auth.magic_link", Locale: "en", Subject: "Hi", BodyHTML: "<p>Body</p>"}
	s.Nil(facades.Orm().Query().Create(&template))
	tid := fmt.Sprintf("%d", template.ID)

	// Email templates (M10).
	s.get(cookie, "/admin/email-templates").AssertOk()
	s.get(cookie, "/admin/email-templates/"+tid).AssertOk()
	s.patch(cookie, "/admin/email-templates/"+tid, "subject=Hi&body=<p>Body</p>").AssertFound()
	s.post(cookie, "/admin/email-templates/"+tid+"/reset", "").AssertFound()
	s.post(cookie, "/admin/email-templates/"+tid+"/test", "").AssertFound()

	// Admin 2FA settings (M12).
	s.get(cookie, "/admin/settings/two-factor").AssertOk()
	s.post(cookie, "/admin/settings/two-factor/enable", "").AssertFound()
	s.post(cookie, "/admin/settings/two-factor/disable", "code=000000").AssertFound()
	s.post(cookie, "/admin/settings/two-factor/recovery-codes", "").AssertFound()

	// User management (M7/M13).
	s.post(cookie, fmt.Sprintf("/admin/users/%d/export", user.ID), "").AssertOk()
	s.post(cookie, fmt.Sprintf("/admin/users/%d/suspend", user.ID), "").AssertFound()
	s.post(cookie, fmt.Sprintf("/admin/users/%d/unsuspend", user.ID), "").AssertFound()

	// Impersonation last: the panel is unreachable while it runs (I10).
	s.post(cookie, fmt.Sprintf("/admin/users/%d/impersonate", user.ID), "").AssertFound()
	s.post(cookie, "/impersonation/exit", "").AssertFound()
	s.del(cookie, fmt.Sprintf("/admin/users/%d", user.ID)).AssertFound()
}

// enableTwoFactorFeature switches the global 2FA gate on (default off).
func (s *FinalQATestSuite) enableTwoFactorFeature() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"security.two_factor_enabled": "true"}))
}

// teamsMustCreate seeds a team without leaking the error tuple shape around.
func (s *FinalQATestSuite) teamsMustCreate(owner *models.User, name string) *models.Team {
	team, err := s.teams.CreateTeam(owner, name)
	s.Nil(err)

	return team
}
