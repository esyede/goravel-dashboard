package feature

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type TeamFlowTestSuite struct {
	suite.Suite
	tests.TestCase
	auth  *services.AuthService
	teams *services.TeamService
}

func TestTeamFlowTestSuite(t *testing.T) {
	suite.Run(t, new(TeamFlowTestSuite))
}

func (s *TeamFlowTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.teams = services.NewTeamService()
}

func (s *TeamFlowTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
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

func (s *TeamFlowTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *TeamFlowTestSuite) TestDashboardRedirectsToTeamDashboard() {
	owner := s.user("Ayu", "ayu@example.com")
	s.Nil(createTeam(owner))
	cookie := s.login("ayu@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get("/dashboard")
	s.Nil(err)
	res.AssertFound()
	s.Contains(res.Headers().Get("Location"), "/teams/")
}

func (s *TeamFlowTestSuite) TestTeamDashboardSharesCurrentTeam() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	cookie := s.login("ayu@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/dashboard", team.ID))
	s.Nil(err)
	res.AssertOk()
	body := s.content(res)
	s.Contains(body, "<b>Acme</b>")                                                 // current team in the header
	s.Contains(body, "ayu@example.com · Owner")                                     // role in the user menu
	s.Contains(body, fmt.Sprintf(`href="/teams/%d/projects/create"`, team.ID)) // manage_projects → New project
}

func (s *TeamFlowTestSuite) TestNonMemberGets403() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	s.user("Budi", "budi@example.com")
	cookie := s.login("budi@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/dashboard", team.ID))
	s.Nil(err)
	res.AssertStatus(403)
}

func (s *TeamFlowTestSuite) TestUnknownTeamGets403() {
	s.user("Ayu", "ayu@example.com")
	cookie := s.login("ayu@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get("/teams/99999/dashboard")
	s.Nil(err)
	res.AssertStatus(403)
}

func (s *TeamFlowTestSuite) TestSharedAuthTeamsListed() {
	owner := s.user("Ayu", "ayu@example.com")
	_, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	cookie := s.login("ayu@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get("/notifications")
	s.Nil(err)
	res.AssertOk()
	// The shell names the user's team and their role (owner).
	res.AssertSee([]string{"<b>Acme</b>", "· Owner"}, false)
}

// D3: a user holds one team — the create page redirects once they have one.
func (s *TeamFlowTestSuite) TestCreatePageOnlyWithoutTeam() {
	owner := s.user("Ayu", "ayu@example.com")
	_, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	cookie := s.login("ayu@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get("/teams/create")
	s.Nil(err)
	res.AssertFound()
	s.Equal("/dashboard", res.Headers().Get("Location"))

	res, err = s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/teams", strings.NewReader("name=Second"))
	s.Nil(err)
	res.AssertFound()

	total, err := facades.Orm().Query().Model(&models.Team{}).Count()
	s.Nil(err)
	s.Equal(int64(1), total)
}

func (s *TeamFlowTestSuite) TestCreateRenameDeleteFlow() {
	s.user("Ayu", "ayu@example.com")
	cookie := s.login("ayu@example.com")

	form := url.Values{"name": {"Acme"}}.Encode()
	created, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/teams", strings.NewReader(form))
	s.Nil(err)
	created.AssertFound()
	location := created.Headers().Get("Location")
	s.Contains(location, "/teams/")

	var team models.Team
	s.Nil(facades.Orm().Query().Where("name", "Acme").FirstOrFail(&team))

	renamed, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d", team.ID), strings.NewReader(url.Values{"name": {"Renamed"}}.Encode()))
	s.Nil(err)
	renamed.AssertFound()

	var check models.Team
	s.Nil(facades.Orm().Query().Where("id", team.ID).FirstOrFail(&check))
	s.Equal("Renamed", check.Name)

	deleted, err := s.Http(s.T()).WithCookie(cookie).Delete(fmt.Sprintf("/teams/%d", team.ID), nil)
	s.Nil(err)
	deleted.AssertFound()
	s.Equal("/dashboard", deleted.Headers().Get("Location"))

	total, err := facades.Orm().Query().Model(&models.Team{}).Where("id", team.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)
}

func (s *TeamFlowTestSuite) TestRenameRequiresManageSettings() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	s.user("Budi", "budi@example.com")
	cookie := s.login("budi@example.com")

	var budi models.User
	s.Nil(facades.Orm().Query().Where("email", "budi@example.com").FirstOrFail(&budi))
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: team.ID,
		UserID: budi.ID,
		Role:   services.RoleEditor,
	}))

	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d", team.ID), strings.NewReader(url.Values{"name": {"Hacked"}}.Encode()))
	s.Nil(err)
	res.AssertFound()

	var check models.Team
	s.Nil(facades.Orm().Query().Where("id", team.ID).FirstOrFail(&check))
	s.Equal("Acme", check.Name)
}

func (s *TeamFlowTestSuite) TestDeleteOwnerOnly() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	s.user("Budi", "budi@example.com")
	cookie := s.login("budi@example.com")

	var budi models.User
	s.Nil(facades.Orm().Query().Where("email", "budi@example.com").FirstOrFail(&budi))
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: team.ID,
		UserID: budi.ID,
		Role:   services.RoleAdmin,
	}))

	res, err := s.Http(s.T()).WithCookie(cookie).Delete(fmt.Sprintf("/teams/%d", team.ID), nil)
	s.Nil(err)
	res.AssertFound()

	total, err := facades.Orm().Query().Model(&models.Team{}).Where("id", team.ID).Count()
	s.Nil(err)
	s.Equal(int64(1), total)
}

func (s *TeamFlowTestSuite) TestUpdateMemberRoleOwnerOnly() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	budi := s.user("Budi", "budi@example.com")
	citra := s.user("Citra", "citra@example.com")
	for _, member := range []*models.User{budi, citra} {
		s.Nil(facades.Orm().Query().Create(&models.TeamUser{
			TeamID: team.ID,
			UserID: member.ID,
			Role:   services.RoleEditor,
		}))
	}

	budiCookie := s.login("budi@example.com")
	res, err := s.Http(s.T()).WithCookie(budiCookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d/members/%d", team.ID, citra.ID),
			strings.NewReader(url.Values{"role": {"admin"}}.Encode()))
	s.Nil(err)
	res.AssertFound()

	var membership models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", team.ID).Where("user_id", citra.ID).FirstOrFail(&membership))
	s.Equal(services.RoleEditor, membership.Role)

	ownerCookie := s.login("ayu@example.com")
	res, err = s.Http(s.T()).WithCookie(ownerCookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d/members/%d", team.ID, citra.ID),
			strings.NewReader(url.Values{"role": {"viewer"}}.Encode()))
	s.Nil(err)
	res.AssertFound()

	s.Nil(facades.Orm().Query().Where("team_id", team.ID).Where("user_id", citra.ID).FirstOrFail(&membership))
	s.Equal(services.RoleViewer, membership.Role)
	s.False(services.RolePermissions(membership.Role).Can("manage_projects"))
}

func (s *TeamFlowTestSuite) TestOwnerRowLocked() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	cookie := s.login("ayu@example.com")
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d/members/%d", team.ID, owner.ID),
			strings.NewReader(url.Values{"role": {"viewer"}}.Encode()))
	s.Nil(err)
	res.AssertFound()

	var membership models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", team.ID).Where("user_id", owner.ID).FirstOrFail(&membership))
	s.True(services.RolePermissions(membership.Role).Can("manage_settings"))
}

func (s *TeamFlowTestSuite) TestRemoveMemberAndLeave() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	budi := s.user("Budi", "budi@example.com")
	citra := s.user("Citra", "citra@example.com")
	for _, member := range []*models.User{budi, citra} {
		s.Nil(facades.Orm().Query().Create(&models.TeamUser{
			TeamID: team.ID,
			UserID: member.ID,
			Role:   services.RoleEditor,
		}))
	}

	budiCookie := s.login("budi@example.com")
	res, err := s.Http(s.T()).WithCookie(budiCookie).Delete(fmt.Sprintf("/teams/%d/members/%d", team.ID, citra.ID), nil)
	s.Nil(err)
	res.AssertFound()

	total, err := facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", team.ID).Where("user_id", citra.ID).Count()
	s.Nil(err)
	s.Equal(int64(1), total)

	citraCookie := s.login("citra@example.com")
	res, err = s.Http(s.T()).WithCookie(citraCookie).Delete(fmt.Sprintf("/teams/%d/members/%d", team.ID, citra.ID), nil)
	s.Nil(err)
	res.AssertFound()
	s.Equal("/dashboard", res.Headers().Get("Location"))

	total, err = facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", team.ID).Where("user_id", citra.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)

	ownerCookie := s.login("ayu@example.com")
	res, err = s.Http(s.T()).WithCookie(ownerCookie).Delete(fmt.Sprintf("/teams/%d/members/%d", team.ID, owner.ID), nil)
	s.Nil(err)
	res.AssertFound()

	total, err = facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", team.ID).Where("user_id", owner.ID).Count()
	s.Nil(err)
	s.Equal(int64(1), total)
}

func (s *TeamFlowTestSuite) TestMembersPageRenders() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	cookie := s.login("ayu@example.com")
	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/settings/members", team.ID))
	s.Nil(err)
	res.AssertOk()
	res.AssertSee([]string{"data-member=", `label-primary">Owner`}, false)
	// The owner holds no invite seat: 0 of 5 used (D3, I4).
	res.AssertSee([]string{"0 / 5 invited"}, false)
}

func (s *TeamFlowTestSuite) TestDashboardContent() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	_, err = services.NewProjectService().Create(owner, team, "Website", "")
	s.Nil(err)
	_, err = services.NewInvitationService().Invite(owner, team, "budi@example.com", services.RoleEditor)
	s.Nil(err)

	cookie := s.login("ayu@example.com")
	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/dashboard", team.ID))
	s.Nil(err)
	res.AssertOk()

	body := s.content(res)
	s.Contains(body, `data-members="1"`)
	s.Contains(body, `data-stat="projects">1<`)
	s.Contains(body, `data-pending="1"`)
	s.Contains(body, `data-stat="seats">1 / 5<`)
	s.Contains(body, `data-step="project" data-done="true"`)
	s.Contains(body, `data-step="invite" data-done="true"`)
	s.Contains(body, `data-step="rename" data-done="false"`)

	// Renaming the team ticks the last checklist item (M5-3). Timestamps are
	// second-precision, so cross a second boundary first.
	time.Sleep(1100 * time.Millisecond)
	s.Nil(s.teams.RenameTeam(owner, team, "Acme Inc"))

	follow, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/dashboard", team.ID))
	s.Nil(err)
	// All steps done: the checklist box disappears.
	s.NotContains(s.content(follow), `data-step="rename"`)
}

// M8-4: the full audit trail is browsable and paginated (§6).
func (s *TeamFlowTestSuite) TestActivityPageListsAndPaginates() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	cookie := s.login("ayu@example.com")

	for i := 0; i < 30; i++ {
		s.Nil(facades.Orm().Query().Create(&models.ActivityLog{
			ActorType: "user", ActorID: &owner.ID,
			TeamID: &team.ID, SubjectType: "team", SubjectID: &team.ID,
			Action: "team.create",
		}))
	}

	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/activity", team.ID))
	s.Nil(err)
	res.AssertOk()
	s.Contains(s.content(res), `data-total="30"`)
	s.Contains(s.content(res), `?page=2"`)

	tail, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/activity?page=2", team.ID))
	s.Nil(err)
	tail.AssertOk()
	s.Contains(s.content(tail), `aria-current="page">2<`)

	// Non-members stay out (TeamAccess).
	s.user("Budi", "budi@example.com")
	outsider, err := s.Http(s.T()).WithCookie(s.login("budi@example.com")).Get(fmt.Sprintf("/teams/%d/activity", team.ID))
	s.Nil(err)
	outsider.AssertStatus(403)
}

func (s *TeamFlowTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}

// createTeam gives the user a team of their own (auto-registration creates none, D3).
func createTeam(user *models.User) error {
	_, err := services.NewTeamService().CreateTeam(user, user.Name)

	return err
}

// The team trail filters by member and by action category.
func (s *TeamFlowTestSuite) TestActivityFiltersByMemberAndCategory() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	other := s.user("Budi", "budi@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: team.ID, UserID: other.ID, Role: services.RoleEditor}))
	for _, entry := range []struct {
		actor  *models.User
		action string
	}{{owner, "project.create"}, {owner, "member.joined"}, {other, "project.update"}} {
		s.Nil(facades.Orm().Query().Create(&models.ActivityLog{ActorType: "user", ActorID: &entry.actor.ID, TeamID: &team.ID, Action: entry.action}))
	}
	cookie := s.login("ayu@example.com")
	base := fmt.Sprintf("/teams/%d/activity", team.ID)

	get := func(query string) string {
		res, err := s.Http(s.T()).WithCookie(cookie).Get(base + query)
		s.Nil(err)
		res.AssertOk()
		return s.content(res)
	}
	m := get(fmt.Sprintf("?member=%d", other.ID))
	s.Contains(m, `data-total="1"`)
	s.Contains(get("?category=project"), `data-total="2"`)
	s.Contains(get(fmt.Sprintf("?category=project&member=%d", owner.ID)), `data-total="1"`)
	// The category select only offers categories the team has.
	s.Contains(get(""), `<option value="member">`)
	s.Contains(get("?category=nope"), `data-total="3"`)
}

// Members: role filter, join date and last sign-in.
func (s *TeamFlowTestSuite) TestMembersFilterByRole() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	editor := s.user("Budi", "budi@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: team.ID, UserID: editor.ID, Role: services.RoleEditor}))
	cookie := s.login("ayu@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/settings/members?role=editor", team.ID))
	s.Nil(err)
	body := s.content(res)
	s.Contains(body, fmt.Sprintf(`data-member="%d"`, editor.ID))
	s.NotContains(body, fmt.Sprintf(`data-member="%d"`, owner.ID))
	s.Contains(body, "Never") // Budi never signed in
}

// Admin entries (support work such as impersonation) name the admin and say
// so; system entries say "System"; nobody is an anonymous "Someone".
func (s *TeamFlowTestSuite) TestActivityNamesAdminAndSystemActors() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	admin := &models.Admin{Name: "Root", Email: "admin@saas.test", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))
	s.Nil(facades.Orm().Query().Create(&models.ActivityLog{ActorType: "admin", ActorID: &admin.ID, TeamID: &team.ID, Action: "api_token.created"}))
	s.Nil(facades.Orm().Query().Create(&models.ActivityLog{ActorType: "system", TeamID: &team.ID, Action: "team.update"}))

	res, err := s.Http(s.T()).WithCookie(s.login("ayu@example.com")).Get(fmt.Sprintf("/teams/%d/activity", team.ID))
	s.Nil(err)
	body := s.content(res)
	s.Contains(body, "Root (admin)")
	s.Contains(body, "System")
	s.NotContains(body, "Someone")
}
