package feature

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type TeamFlowTestSuite struct {
	tests.FeatureSuite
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

func (s *TeamFlowTestSuite) TestDashboardRedirectsToTeamDashboard() {
	owner := s.User("Ayu", "ayu@example.com")
	s.Nil(createTeam(owner))
	cookie := s.MemberLogin("ayu@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get("/dashboard")
	s.Nil(err)
	res.AssertFound()
	s.Contains(res.Headers().Get("Location"), "/teams/")
}

func (s *TeamFlowTestSuite) TestTeamDashboardSharesCurrentTeam() {
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	cookie := s.MemberLogin("ayu@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/dashboard", team.ID))
	s.Nil(err)
	res.AssertOk()
	body := s.Content(res)
	s.Contains(body, "<b>Acme</b>")                                         // current team in the header
	s.Contains(body, "ayu@example.com · Owner")                             // role in the user menu
	s.Contains(body, fmt.Sprintf(`href="/teams/%d/settings/api"`, team.ID)) // manage_settings → API tokens nav
}

func (s *TeamFlowTestSuite) TestNonMemberGets403() {
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	s.User("Budi", "budi@example.com")
	cookie := s.MemberLogin("budi@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/dashboard", team.ID))
	s.Nil(err)
	res.AssertStatus(403)
}

func (s *TeamFlowTestSuite) TestUnknownTeamGets403() {
	s.User("Ayu", "ayu@example.com")
	cookie := s.MemberLogin("ayu@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get("/teams/99999/dashboard")
	s.Nil(err)
	res.AssertStatus(403)
}

func (s *TeamFlowTestSuite) TestSharedAuthTeamsListed() {
	owner := s.User("Ayu", "ayu@example.com")
	_, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	cookie := s.MemberLogin("ayu@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get("/notifications")
	s.Nil(err)
	res.AssertOk()
	// The shell names the user's team and their role (owner).
	res.AssertSee([]string{"<b>Acme</b>", "· Owner"}, false)
}

// D3: members start teams up to the admin limit and switch between them.
func (s *TeamFlowTestSuite) TestMembersStartTeamsUpToTheLimitAndSwitch() {
	owner := s.User("Ayu", "ayu@example.com")
	first, err := s.teams.CreateTeam(owner, "First")
	s.Nil(err)
	cookie := s.MemberLogin("ayu@example.com")

	res := s.Get(cookie, "/teams/create")
	res.AssertFound()
	s.Equal("/dashboard", res.Headers().Get("Location"))
	res = s.PostForm(cookie, "/teams", "name=Second")
	s.Equal("/dashboard", res.Headers().Get("Location"))
	s.Contains(s.Content(s.Get(cookie, fmt.Sprintf("/teams/%d/dashboard", first.ID))), flashed("team.limit_reached"))
	s.Equal(int64(1), s.teamCount())

	s.Empty(services.NewSettingsService().Update(map[string]string{"limits.teams_per_user": "2"}))
	body := s.Content(s.Get(cookie, fmt.Sprintf("/teams/%d/dashboard", first.ID)))
	s.Contains(body, "data-team-menu")
	s.Contains(body, "data-create-team")

	res = s.PostForm(cookie, "/teams", "name=Second")
	var second models.Team
	s.Nil(facades.Orm().Query().Where("name", "Second").FirstOrFail(&second))
	s.Equal(fmt.Sprintf("/teams/%d/dashboard", second.ID), res.Headers().Get("Location"))
	s.Equal(fmt.Sprintf("/teams/%d/dashboard", second.ID), s.Get(cookie, "/dashboard").Headers().Get("Location"))

	// Opening a team makes it current; the menu lists both, the current one checked.
	body = s.Content(s.Get(cookie, fmt.Sprintf("/teams/%d/dashboard", first.ID)))
	s.Contains(body, "data-team-menu")
	s.Contains(body, fmt.Sprintf(`<a href="/teams/%d/dashboard" aria-current="true"><i class="fa fa-check-circle text-primary"></i> First</a>`, first.ID))
	s.Contains(body, fmt.Sprintf(`<a href="/teams/%d/dashboard"><i class="fa fa-circle-o text-muted"></i> Second</a>`, second.ID))
	s.NotContains(body, "data-create-team")
	s.Equal(fmt.Sprintf("/teams/%d/dashboard", first.ID), s.Get(cookie, "/dashboard").Headers().Get("Location"))

	s.Equal("/dashboard", s.PostForm(cookie, "/teams", "name=Third").Headers().Get("Location"))
	s.Equal(int64(2), s.teamCount())
}

// A member of someone else's team sees that team's role on its pages.
func (s *TeamFlowTestSuite) TestTeamPagesUseTheRoleInThatTeam() {
	owner := s.User("Ayu", "ayu@example.com")
	acme, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	budi := s.User("Budi", "budi@example.com")
	own, err := s.teams.CreateTeam(budi, "Budi's own")
	s.Nil(err)
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: acme.ID, UserID: budi.ID, Role: services.RoleViewer}))
	cookie := s.MemberLogin("budi@example.com")

	body := s.Content(s.Get(cookie, fmt.Sprintf("/teams/%d/dashboard", acme.ID)))
	s.Contains(body, "<b>Acme</b>")
	s.Contains(body, "· Viewer")
	s.Get(cookie, fmt.Sprintf("/teams/%d/settings/api", acme.ID)).AssertStatus(403)

	body = s.Content(s.Get(cookie, fmt.Sprintf("/teams/%d/dashboard", own.ID)))
	s.Contains(body, "· Owner")
	s.Get(cookie, fmt.Sprintf("/teams/%d/settings/api", own.ID)).AssertOk()
}

func (s *TeamFlowTestSuite) teamCount() int64 {
	total, err := facades.Orm().Query().Model(&models.Team{}).Count()
	s.Nil(err)

	return total
}

func (s *TeamFlowTestSuite) TestCreateRenameDeleteFlow() {
	s.User("Ayu", "ayu@example.com")
	cookie := s.MemberLogin("ayu@example.com")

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
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	s.User("Budi", "budi@example.com")
	cookie := s.MemberLogin("budi@example.com")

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
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	s.User("Budi", "budi@example.com")
	cookie := s.MemberLogin("budi@example.com")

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
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	budi := s.User("Budi", "budi@example.com")
	citra := s.User("Citra", "citra@example.com")
	for _, member := range []*models.User{budi, citra} {
		s.Nil(facades.Orm().Query().Create(&models.TeamUser{
			TeamID: team.ID,
			UserID: member.ID,
			Role:   services.RoleEditor,
		}))
	}

	budiCookie := s.MemberLogin("budi@example.com")
	res, err := s.Http(s.T()).WithCookie(budiCookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d/members/%d", team.ID, citra.ID),
			strings.NewReader(url.Values{"role": {"admin"}}.Encode()))
	s.Nil(err)
	res.AssertFound()

	var membership models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", team.ID).Where("user_id", citra.ID).FirstOrFail(&membership))
	s.Equal(services.RoleEditor, membership.Role)

	ownerCookie := s.MemberLogin("ayu@example.com")
	res, err = s.Http(s.T()).WithCookie(ownerCookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d/members/%d", team.ID, citra.ID),
			strings.NewReader(url.Values{"role": {"viewer"}}.Encode()))
	s.Nil(err)
	res.AssertFound()

	s.Nil(facades.Orm().Query().Where("team_id", team.ID).Where("user_id", citra.ID).FirstOrFail(&membership))
	s.Equal(services.RoleViewer, membership.Role)
	s.False(services.RolePermissions(membership.Role).Can("manage_members"))
}

func (s *TeamFlowTestSuite) TestOwnerRowLocked() {
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	cookie := s.MemberLogin("ayu@example.com")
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
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	budi := s.User("Budi", "budi@example.com")
	citra := s.User("Citra", "citra@example.com")
	for _, member := range []*models.User{budi, citra} {
		s.Nil(facades.Orm().Query().Create(&models.TeamUser{
			TeamID: team.ID,
			UserID: member.ID,
			Role:   services.RoleEditor,
		}))
	}

	budiCookie := s.MemberLogin("budi@example.com")
	res, err := s.Http(s.T()).WithCookie(budiCookie).Delete(fmt.Sprintf("/teams/%d/members/%d", team.ID, citra.ID), nil)
	s.Nil(err)
	res.AssertFound()

	total, err := facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", team.ID).Where("user_id", citra.ID).Count()
	s.Nil(err)
	s.Equal(int64(1), total)

	citraCookie := s.MemberLogin("citra@example.com")
	res, err = s.Http(s.T()).WithCookie(citraCookie).Delete(fmt.Sprintf("/teams/%d/members/%d", team.ID, citra.ID), nil)
	s.Nil(err)
	res.AssertFound()
	s.Equal("/dashboard", res.Headers().Get("Location"))

	total, err = facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", team.ID).Where("user_id", citra.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), total)

	ownerCookie := s.MemberLogin("ayu@example.com")
	res, err = s.Http(s.T()).WithCookie(ownerCookie).Delete(fmt.Sprintf("/teams/%d/members/%d", team.ID, owner.ID), nil)
	s.Nil(err)
	res.AssertFound()

	total, err = facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", team.ID).Where("user_id", owner.ID).Count()
	s.Nil(err)
	s.Equal(int64(1), total)
}

func (s *TeamFlowTestSuite) TestMembersPageRenders() {
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	cookie := s.MemberLogin("ayu@example.com")
	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/settings/members", team.ID))
	s.Nil(err)
	res.AssertOk()
	res.AssertSee([]string{"data-member=", `label-primary">Owner`}, false)
	// The owner holds no invite seat: 0 of 5 used (D3, I4).
	res.AssertSee([]string{"0 / 5 invited"}, false)
}

func (s *TeamFlowTestSuite) TestDashboardContent() {
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	_, err = services.NewInvitationService().Invite(owner, team, "budi@example.com", services.RoleEditor)
	s.Nil(err)

	cookie := s.MemberLogin("ayu@example.com")
	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/dashboard", team.ID))
	s.Nil(err)
	res.AssertOk()

	body := s.Content(res)
	s.Contains(body, `data-members="1"`)
	s.Contains(body, `data-stat="members">1<`) // the owner
	s.NotContains(body, `data-stat="projects"`)
	s.Contains(body, `data-pending="1"`)
	s.Contains(body, `data-stat="seats">1 / 5<`)
	s.NotContains(body, `data-step="project"`)
	s.Contains(body, `data-step="invite" data-done="true"`)
	s.Contains(body, `data-step="rename" data-done="false"`)

	// Renaming the team ticks the last checklist item (M5-3). Timestamps are
	// second-precision, so cross a second boundary first.
	time.Sleep(1100 * time.Millisecond)
	s.Nil(s.teams.RenameTeam(owner, team, "Acme Inc"))

	follow, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/dashboard", team.ID))
	s.Nil(err)
	// All steps done: the checklist box disappears.
	s.NotContains(s.Content(follow), `data-step="rename"`)
}

// M8-4: the full audit trail is browsable and paginated (§6).
func (s *TeamFlowTestSuite) TestActivityPageListsAndPaginates() {
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	cookie := s.MemberLogin("ayu@example.com")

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
	s.Contains(s.Content(res), `data-total="30"`)
	s.Contains(s.Content(res), `?page=2"`)

	tail, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/activity?page=2", team.ID))
	s.Nil(err)
	tail.AssertOk()
	s.Contains(s.Content(tail), `aria-current="page">2<`)

	// Non-members stay out (TeamAccess).
	s.User("Budi", "budi@example.com")
	outsider, err := s.Http(s.T()).WithCookie(s.MemberLogin("budi@example.com")).Get(fmt.Sprintf("/teams/%d/activity", team.ID))
	s.Nil(err)
	outsider.AssertStatus(403)
}

// createTeam gives the user a team of their own (auto-registration creates none, D3).
func createTeam(user *models.User) error {
	_, err := services.NewTeamService().CreateTeam(user, user.Name)

	return err
}

// The team trail filters by member and by action category.
func (s *TeamFlowTestSuite) TestActivityFiltersByMemberAndCategory() {
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	other := s.User("Budi", "budi@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: team.ID, UserID: other.ID, Role: services.RoleEditor}))
	for _, entry := range []struct {
		actor  *models.User
		action string
	}{{owner, "project.create"}, {owner, "member.joined"}, {other, "project.update"}} {
		s.Nil(facades.Orm().Query().Create(&models.ActivityLog{ActorType: "user", ActorID: &entry.actor.ID, TeamID: &team.ID, Action: entry.action}))
	}
	cookie := s.MemberLogin("ayu@example.com")
	base := fmt.Sprintf("/teams/%d/activity", team.ID)

	get := func(query string) string {
		res, err := s.Http(s.T()).WithCookie(cookie).Get(base + query)
		s.Nil(err)
		res.AssertOk()
		return s.Content(res)
	}
	m := get(fmt.Sprintf("?member=%d", other.ID))
	s.Contains(m, `data-total="1"`)
	s.Contains(get("?category=project"), `data-total="2"`)
	s.Contains(get(fmt.Sprintf("?category=project&member=%d", owner.ID)), `data-total="1"`)
	// The category select only offers categories the team has.
	s.Contains(get(""), `<option value="member">`)
	s.Contains(get("?category=nope"), `data-total="3"`)
}

// The member filter of the trail never renders the whole team: the page
// carries "All members" and the current choice; the rest comes from
// /teams/{team}/members/options as the member types.
func (s *TeamFlowTestSuite) TestActivityMemberFilterLoadsMembersRemotely() {
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	var picked *models.User
	for i := 1; i <= 25; i++ {
		member := s.User(fmt.Sprintf("Member %02d", i), fmt.Sprintf("member%02d@example.com", i))
		s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: team.ID, UserID: member.ID, Role: services.RoleViewer}))
		if i == 7 {
			picked = member
		}
	}
	stranger := s.User("Member 99", "member99@example.com")
	cookie := s.MemberLogin("ayu@example.com")
	get := func(path string) string {
		res, err := s.Http(s.T()).WithCookie(cookie).Get(path)
		s.Nil(err)
		res.AssertOk()
		return s.Content(res)
	}
	base := fmt.Sprintf("/teams/%d", team.ID)

	page := get(base + "/activity")
	s.Contains(page, fmt.Sprintf(`data-remote="%s/members/options"`, base))
	s.NotContains(page, ">Member 01</option>")
	filtered := get(fmt.Sprintf("%s/activity?member=%d", base, picked.ID))
	s.Contains(filtered, ">Member 07</option>")
	s.NotContains(filtered, ">Member 08</option>")
	// Someone outside the team is no choice, even by id.
	s.NotContains(get(fmt.Sprintf("%s/activity?member=%d", base, stranger.ID)), ">Member 99</option>")

	type options struct {
		Items []map[string]string `json:"items"`
		More  bool                `json:"more"`
	}
	var first, search, byEmail options
	s.Nil(json.Unmarshal([]byte(get(base+"/members/options")), &first))
	s.Len(first.Items, 20)
	s.True(first.More)
	s.Equal("Ayu", first.Items[0]["label"])
	s.Nil(json.Unmarshal([]byte(get(base+"/members/options?q=member+2")), &search))
	s.Len(search.Items, 6) // Member 20–25, not Member 99
	s.False(search.More)
	s.Nil(json.Unmarshal([]byte(get(base+"/members/options?q=MEMBER07@")), &byEmail))
	s.Equal([]map[string]string{{"value": fmt.Sprint(picked.ID), "label": "Member 07"}}, byEmail.Items)
	// LIKE wildcards are literal.
	s.Contains(get(base+"/members/options?q=%25"), `"items":[]`)

	// Non-members stay out (TeamAccess).
	outsider, err := s.Http(s.T()).WithCookie(s.MemberLogin("member99@example.com")).Get(base + "/members/options")
	s.Nil(err)
	outsider.AssertStatus(403)
}

// Members: role filter, join date and last sign-in.
func (s *TeamFlowTestSuite) TestMembersFilterByRole() {
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	editor := s.User("Budi", "budi@example.com")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: team.ID, UserID: editor.ID, Role: services.RoleEditor}))
	cookie := s.MemberLogin("ayu@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/settings/members?role=editor", team.ID))
	s.Nil(err)
	body := s.Content(res)
	s.Contains(body, fmt.Sprintf(`data-member="%d"`, editor.ID))
	s.NotContains(body, fmt.Sprintf(`data-member="%d"`, owner.ID))
	s.Contains(body, "Never") // Budi never signed in
}

// Admin entries (support work such as impersonation) name the admin and say
// so; system entries say "System"; nobody is an anonymous "Someone".
func (s *TeamFlowTestSuite) TestActivityNamesAdminAndSystemActors() {
	owner := s.User("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)
	admin := &models.Admin{Name: "Root", Email: "admin@saas.test", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))
	s.Nil(facades.Orm().Query().Create(&models.ActivityLog{ActorType: "admin", ActorID: &admin.ID, TeamID: &team.ID, Action: "api_token.created"}))
	s.Nil(facades.Orm().Query().Create(&models.ActivityLog{ActorType: "system", TeamID: &team.ID, Action: "team.update"}))

	res, err := s.Http(s.T()).WithCookie(s.MemberLogin("ayu@example.com")).Get(fmt.Sprintf("/teams/%d/activity", team.ID))
	s.Nil(err)
	body := s.Content(res)
	s.Contains(body, "Root (admin)")
	s.Contains(body, "System")
	s.NotContains(body, "Someone")
}
