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
	s.Nil(s.teams.EnsurePersonalTeam(owner))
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
	res.AssertSee([]string{`"currentTeam"`, `"isOwner":true`}, false)
	res.AssertSee([]string{`"manage_projects":true`}, false)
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

	res, err := s.Http(s.T()).WithCookie(cookie).Get("/teams/create")
	s.Nil(err)
	res.AssertOk()
	res.AssertSee([]string{`"teams"`, `"isOwner":true`}, false)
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
		TeamID:      team.ID,
		UserID:      budi.ID,
		Permissions: services.PermissionsJSON(services.DefaultPermissions()),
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
		TeamID:      team.ID,
		UserID:      budi.ID,
		Permissions: services.PermissionsJSON(services.AllPermissions()),
	}))

	res, err := s.Http(s.T()).WithCookie(cookie).Delete(fmt.Sprintf("/teams/%d", team.ID), nil)
	s.Nil(err)
	res.AssertFound()

	total, err := facades.Orm().Query().Model(&models.Team{}).Where("id", team.ID).Count()
	s.Nil(err)
	s.Equal(int64(1), total)
}

func (s *TeamFlowTestSuite) TestUpdateMemberPermissionsOwnerOnly() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	budi := s.user("Budi", "budi@example.com")
	citra := s.user("Citra", "citra@example.com")
	for _, member := range []*models.User{budi, citra} {
		s.Nil(facades.Orm().Query().Create(&models.TeamUser{
			TeamID:      team.ID,
			UserID:      member.ID,
			Permissions: services.PermissionsJSON(services.DefaultPermissions()),
		}))
	}

	budiCookie := s.login("budi@example.com")
	res, err := s.Http(s.T()).WithCookie(budiCookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d/members/%d", team.ID, citra.ID),
			strings.NewReader(url.Values{"manage_projects": {"true"}, "manage_members": {"true"}, "manage_settings": {"true"}}.Encode()))
	s.Nil(err)
	res.AssertFound()

	var membership models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", team.ID).Where("user_id", citra.ID).FirstOrFail(&membership))
	s.False(services.ParsePermissions(membership.Permissions).Can("manage_members"))

	ownerCookie := s.login("ayu@example.com")
	res, err = s.Http(s.T()).WithCookie(ownerCookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d/members/%d", team.ID, citra.ID),
			strings.NewReader(url.Values{"manage_projects": {"true"}, "manage_members": {"true"}, "manage_settings": {"false"}}.Encode()))
	s.Nil(err)
	res.AssertFound()

	s.Nil(facades.Orm().Query().Where("team_id", team.ID).Where("user_id", citra.ID).FirstOrFail(&membership))
	flags := services.ParsePermissions(membership.Permissions)
	s.True(flags.Can("manage_members"))
	s.False(flags.Can("manage_settings"))
}

func (s *TeamFlowTestSuite) TestOwnerRowLocked() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	cookie := s.login("ayu@example.com")
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(fmt.Sprintf("/teams/%d/members/%d", team.ID, owner.ID),
			strings.NewReader(url.Values{"manage_projects": {"false"}, "manage_members": {"false"}, "manage_settings": {"false"}}.Encode()))
	s.Nil(err)
	res.AssertFound()

	var membership models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", team.ID).Where("user_id", owner.ID).FirstOrFail(&membership))
	s.True(services.ParsePermissions(membership.Permissions).Can("manage_settings"))
}

func (s *TeamFlowTestSuite) TestRemoveMemberAndLeave() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	budi := s.user("Budi", "budi@example.com")
	citra := s.user("Citra", "citra@example.com")
	for _, member := range []*models.User{budi, citra} {
		s.Nil(facades.Orm().Query().Create(&models.TeamUser{
			TeamID:      team.ID,
			UserID:      member.ID,
			Permissions: services.PermissionsJSON(services.DefaultPermissions()),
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
	res.AssertSee([]string{`"members"`, `"manage_projects"`}, false)
	res.AssertSee([]string{`"pending"`, `"slotsUsed":1`, `"memberLimit":5`}, false)
}

func (s *TeamFlowTestSuite) TestVisitingTeamRemembersCurrentTeam() {
	owner := s.user("Ayu", "ayu@example.com")
	first, err := s.teams.CreateTeam(owner, "First")
	s.Nil(err)
	second, err := s.teams.CreateTeam(owner, "Second")
	s.Nil(err)

	cookie := s.login("ayu@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/dashboard", first.ID))
	s.Nil(err)
	res.AssertOk()

	var user models.User
	s.Nil(facades.Orm().Query().Where("id", owner.ID).FirstOrFail(&user))
	s.Equal(first.ID, user.CurrentTeamID)

	_, err = s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/dashboard", second.ID))
	s.Nil(err)

	s.Nil(facades.Orm().Query().Where("id", owner.ID).FirstOrFail(&user))
	s.Equal(second.ID, user.CurrentTeamID)
}

func (s *TeamFlowTestSuite) TestDashboardContent() {
	owner := s.user("Ayu", "ayu@example.com")
	team, err := s.teams.CreateTeam(owner, "Acme")
	s.Nil(err)

	_, err = services.NewProjectService().Create(owner, team, "Website", "")
	s.Nil(err)
	_, err = services.NewInvitationService().Invite(owner, team, "budi@example.com", services.Permissions{ManageProjects: true})
	s.Nil(err)

	cookie := s.login("ayu@example.com")
	res, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/dashboard", team.ID))
	s.Nil(err)
	res.AssertOk()

	body := s.content(res)
	s.Contains(body, `"members":1`)
	s.Contains(body, `"projects":1`)
	s.Contains(body, `"pending":1`)
	s.Contains(body, `"slotsUsed":2`)
	s.Contains(body, `"checklist":{"invite":true,"project":true,"rename":false}`)

	// Renaming the team ticks the last checklist item (M5-3). Timestamps are
	// second-precision, so cross a second boundary first.
	time.Sleep(1100 * time.Millisecond)
	s.Nil(s.teams.RenameTeam(owner, team, "Acme Inc"))

	follow, err := s.Http(s.T()).WithCookie(cookie).Get(fmt.Sprintf("/teams/%d/dashboard", team.ID))
	s.Nil(err)
	s.Contains(s.content(follow), `"rename":true`)
}

func (s *TeamFlowTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
