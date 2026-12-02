package feature

import (
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

// The team invite limit (invited people) is an admin setting.
type LimitsTestSuite struct {
	tests.FeatureSuite
	auth      *services.AuthService
	adminAuth *services.AdminAuthService
	settings  *services.SettingsService
}

func TestLimitsTestSuite(t *testing.T) {
	suite.Run(t, new(LimitsTestSuite))
}

func (s *LimitsTestSuite) SetupTest() {
	s.TruncateAllTables()
	services.ForgetSettingsCache()
	s.auth = services.NewAuthService()
	s.adminAuth = services.NewAdminAuthService()
	s.settings = services.NewSettingsService()
}

func (s *LimitsTestSuite) TestDefaultsAndValidation() {
	s.Equal(5, services.TeamInviteLimit())

	s.NotEmpty(s.settings.Update(map[string]string{"limits.team_invites": "0"}))
	s.NotEmpty(s.settings.Update(map[string]string{"limits.team_invites": "abc"}))
	// The retired project limit is no longer a whitelisted key.
	s.NotEmpty(s.settings.Update(map[string]string{"limits.team_projects": "3"}))
	s.Empty(s.settings.Update(map[string]string{"limits.team_invites": "8"}))
	s.Equal(8, services.TeamInviteLimit())
}

// The limits are edited in their features' settings modal (Settings ›
// Features); the System page no longer has them.
func (s *LimitsTestSuite) TestAdminEditsLimits() {
	s.Nil(facades.Orm().Query().Create(&models.Admin{Name: "Root", Email: "admin@saas.test", Locale: "en"}))
	admin := s.AdminLogin("admin@saas.test")

	s.NotContains(s.Content(s.Get(admin, "/admin/settings")), "team_invite_limit")
	modal := s.Content(s.Get(admin, "/admin/features/invitations/settings"))
	s.Contains(modal, `name="limits__team_invites" value="5"`)

	s.PatchForm(admin, "/admin/features/invitations/settings", "limits__team_invites=12&invitations__expiry_days=7").AssertStatus(303)
	s.Equal(12, services.TeamInviteLimit())

	// Out-of-range values are refused with the bounds, and nothing is stored.
	res := s.PatchForm(admin, "/admin/features/invitations/settings", "limits__team_invites=0&invitations__expiry_days=7")
	res.AssertStatus(422)
	s.Contains(s.Content(res), "from 1 to 1000")
	s.Equal(12, services.TeamInviteLimit())
}

// The invite limit follows the setting.
func (s *LimitsTestSuite) TestInviteLimitFollowsSetting() {
	owner := s.User("Ayu", "ayu@example.com")
	team, err := services.NewTeamService().CreateTeam(owner, "Acme")
	s.Nil(err)
	s.Empty(s.settings.Update(map[string]string{"limits.team_invites": "1"}))

	invites := services.NewInvitationService()
	_, err = invites.Invite(owner, team, "one@example.com", services.RoleEditor)
	s.Nil(err)
	_, err = invites.Invite(owner, team, "two@example.com", services.RoleEditor)
	s.ErrorIs(err, services.ErrTeamMemberLimit)

	s.Empty(s.settings.Update(map[string]string{"limits.team_invites": "2"}))
	_, err = invites.Invite(owner, team, "two@example.com", services.RoleEditor)
	s.Nil(err)
}
