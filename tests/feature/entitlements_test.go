package feature

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	contractshttp "github.com/goravel/framework/contracts/http"
	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

// fakeEntitlements answers for the teams it knows, "no opinion" otherwise.
type fakeEntitlements struct {
	limits map[uint]map[string]int
	allows map[uint]map[string]bool
}

func (f *fakeEntitlements) TeamLimit(team *models.Team, key string) (int, bool) {
	value, ok := f.limits[team.ID][key]
	return value, ok
}

func (f *fakeEntitlements) TeamAllows(_ contractshttp.Context, team *models.Team, key string) (bool, bool) {
	value, ok := f.allows[team.ID][key]
	return value, ok
}

// Entitlements (D24): the core asks services.TeamLimit / TeamAllows; without
// a provider the admin defaults apply, a provider decides per team, and the
// global feature switch always wins.
type EntitlementsTestSuite struct {
	tests.FeatureSuite
	owner, other       *models.User
	team, otherTeam    *models.Team
	member, otherOwner *http.Cookie
	fake               *fakeEntitlements
}

func TestEntitlementsTestSuite(t *testing.T) {
	suite.Run(t, new(EntitlementsTestSuite))
}

func (s *EntitlementsTestSuite) SetupTest() {
	s.TruncateAllTables()
	teams := services.NewTeamService()
	s.owner = s.User("Budi", "budi@example.com")
	s.other = s.User("Citra", "citra@example.com")
	var err error
	s.team, err = teams.CreateTeam(s.owner, "Acme")
	s.Require().Nil(err)
	s.otherTeam, err = teams.CreateTeam(s.other, "Globex")
	s.Require().Nil(err)
	s.member = s.MemberLogin("budi@example.com")
	s.otherOwner = s.MemberLogin("citra@example.com")
	s.fake = &fakeEntitlements{limits: map[uint]map[string]int{}, allows: map[uint]map[string]bool{}}
	services.SetEntitlementProviders(s.fake)
}

func (s *EntitlementsTestSuite) TearDownTest() {
	services.ResetEntitlementProviders()
}

// A provider changes one team's invite cap; the other keeps the admin default.
func (s *EntitlementsTestSuite) TestProviderSetsTeamLimit() {
	invitations := services.NewInvitationService()
	s.Equal(5, services.TeamLimit(s.team, services.LimitTeamInvites))

	s.fake.limits[s.team.ID] = map[string]int{services.LimitTeamInvites: 1}
	s.Equal(1, services.TeamLimit(s.team, services.LimitTeamInvites))
	s.Equal(5, services.TeamLimit(s.otherTeam, services.LimitTeamInvites))

	_, err := invitations.Invite(s.owner, s.team, "one@example.com", services.RoleEditor)
	s.Nil(err)
	_, err = invitations.Invite(s.owner, s.team, "two@example.com", services.RoleEditor)
	s.ErrorIs(err, services.ErrTeamMemberLimit)
	for i := range 2 {
		_, err = invitations.Invite(s.other, s.otherTeam, fmt.Sprintf("g%d@example.com", i), services.RoleEditor)
		s.Nil(err)
	}

	s.Contains(s.Content(s.Get(s.member, fmt.Sprintf("/teams/%d/settings/members", s.team.ID))), "1 / 1")
}

// A provider withholds the API from one team: its page, menu, token
// creation and existing tokens all stop; the other team is untouched.
func (s *EntitlementsTestSuite) TestProviderWithholdsAPI() {
	raw, _, err := services.NewApiTokenService().Create(s.owner, s.team, "CI", nil)
	s.Require().Nil(err)
	s.apiGet(raw).AssertOk()
	settings := fmt.Sprintf("/teams/%d/settings/api", s.team.ID)
	s.Contains(sidebar(s.Content(s.Get(s.member, fmt.Sprintf("/teams/%d/dashboard", s.team.ID)))), settings)

	s.fake.allows[s.team.ID] = map[string]bool{services.FeatureAPI: false}

	s.Get(s.member, settings).AssertStatus(http.StatusForbidden)
	s.NotContains(sidebar(s.Content(s.Get(s.member, fmt.Sprintf("/teams/%d/dashboard", s.team.ID)))), settings)
	_, _, err = services.NewApiTokenService().Create(s.owner, s.team, "Another", nil)
	s.ErrorIs(err, services.ErrTeamForbidden)

	res := s.apiGet(raw)
	res.AssertStatus(http.StatusForbidden)
	s.Contains(s.Content(res), `"code":"not_entitled"`)

	s.Get(s.otherOwner, fmt.Sprintf("/teams/%d/settings/api", s.otherTeam.ID)).AssertOk()
}

// A provider withholds invitations: the form disappears and sending is
// refused, for that team only.
func (s *EntitlementsTestSuite) TestProviderWithholdsInvitations() {
	s.fake.allows[s.team.ID] = map[string]bool{services.FeatureInvitations: false}

	members := s.Content(s.Get(s.member, fmt.Sprintf("/teams/%d/settings/members", s.team.ID)))
	s.NotContains(members, fmt.Sprintf(`/teams/%d/invitations"`, s.team.ID))
	s.PostForm(s.member, fmt.Sprintf("/teams/%d/invitations", s.team.ID), "email=x%40example.com&role=editor").AssertStatus(http.StatusForbidden)
	_, err := services.NewInvitationService().Invite(s.owner, s.team, "x@example.com", services.RoleEditor)
	s.ErrorIs(err, services.ErrTeamForbidden)

	_, err = services.NewInvitationService().Invite(s.other, s.otherTeam, "y@example.com", services.RoleEditor)
	s.Nil(err)
}

// The admin's switch beats a provider: a feature off is off for every team.
func (s *EntitlementsTestSuite) TestGlobalSwitchWins() {
	s.fake.allows[s.team.ID] = map[string]bool{services.FeatureAPI: true}
	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(services.FeatureAPI): "false"}))

	s.False(services.TeamAllows(nil, s.team, services.FeatureAPI))
	s.Get(s.member, fmt.Sprintf("/teams/%d/settings/api", s.team.ID)).AssertNotFound()
}

func (s *EntitlementsTestSuite) apiGet(raw string) testinghttp.Response {
	res, err := s.Http(s.T()).WithHeader("Authorization", "Bearer "+raw).Get("/api/v1/me")
	s.Require().Nil(err)

	return res
}

// sidebar is the page's navigation menu (other links, e.g. notifications,
// may point anywhere).
func sidebar(page string) string {
	start := strings.Index(page, `class="sidebar-menu"`)
	if start < 0 {
		return ""
	}
	end := strings.Index(page[start:], "</section>")
	if end < 0 {
		return page[start:]
	}

	return page[start : start+end]
}
