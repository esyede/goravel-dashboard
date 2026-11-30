package unit

import (
	"regexp"
	"strings"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/tests"
)

type ApiTokenServiceTestSuite struct {
	suite.Suite
	tests.TestCase
	tokens *services.ApiTokenService
	teams  *services.TeamService
	owner  *models.User
	team   *models.Team
}

func TestApiTokenServiceTestSuite(t *testing.T) {
	suite.Run(t, new(ApiTokenServiceTestSuite))
}

func (s *ApiTokenServiceTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.tokens = services.NewApiTokenService()
	s.teams = services.NewTeamService()

	s.owner = s.user("Budi")
	team, err := s.teams.CreateTeam(s.owner, "Acme Inc")
	s.Nil(err)
	s.team = team
}

// Acceptance M14-1: the raw credential is sk_ + 32 bytes hex, stored hashed (I15).
func (s *ApiTokenServiceTestSuite) TestCreateMintsHashedCredential() {
	raw, token, err := s.tokens.Create(s.owner, s.team, "CI", nil)
	s.Nil(err)
	s.True(strings.HasPrefix(raw, "sk_"))
	s.True(regexp.MustCompile(`^sk_[0-9a-f]{64}$`).MatchString(raw))
	s.Equal(support.HashToken(raw), token.TokenHash)

	var stored models.ApiToken
	s.Nil(facades.Orm().Query().Where("id", token.ID).FirstOrFail(&stored))
	s.NotEqual(raw, stored.TokenHash)
	s.Nil(stored.LastUsedAt)
	s.Nil(stored.RevokedAt)
}

// I15: only the owner or manage_settings can mint tokens.
func (s *ApiTokenServiceTestSuite) TestCreateRequiresManageSettings() {
	member := s.user("Citra")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: s.team.ID, UserID: member.ID,
		Role: services.RoleEditor,
	}))

	_, _, err := s.tokens.Create(member, s.team, "CI", nil)
	s.ErrorIs(err, services.ErrTeamForbidden)

	memberRow := s.membership(member)
	memberRow.Role = services.RoleAdmin
	s.Nil(facades.Orm().Query().Save(&memberRow))

	_, _, err = s.tokens.Create(member, s.team, "CI", nil)
	s.Nil(err)
}

// Acceptance M14-1: valid / revoked / expired all resolve correctly.
func (s *ApiTokenServiceTestSuite) TestAuthenticateValidRevokedExpired() {
	raw, token, err := s.tokens.Create(s.owner, s.team, "CI", nil)
	s.Nil(err)

	loaded, user, err := s.tokens.Authenticate(raw)
	s.Nil(err)
	s.Equal(token.ID, loaded.ID)
	s.Equal(s.owner.ID, user.ID)

	_, _, err = s.tokens.Authenticate("sk_" + strings.Repeat("0", 64))
	s.ErrorIs(err, services.ErrTokenInvalid)

	_, _, err = s.tokens.Authenticate("")
	s.ErrorIs(err, services.ErrTokenMissing)

	// Expired tokens are refused (I15).
	past := carbon.NewDateTime(carbon.Now().SubDays(1))
	expiredRaw, _, err := s.tokens.Create(s.owner, s.team, "Old", past)
	s.Nil(err)
	_, _, err = s.tokens.Authenticate(expiredRaw)
	s.ErrorIs(err, services.ErrTokenExpired)

	// Revoked tokens are refused (I15).
	s.Nil(s.tokens.Revoke(s.owner, s.team, token))
	_, _, err = s.tokens.Authenticate(raw)
	s.ErrorIs(err, services.ErrTokenInvalid)

	// A suspended owner's tokens are unusable (I9).
	liveRaw, _, err := s.tokens.Create(s.owner, s.team, "Live", nil)
	s.Nil(err)
	s.owner.SuspendedAt = carbon.NewDateTime(carbon.Now())
	s.Nil(facades.Orm().Query().Save(s.owner))
	_, _, err = s.tokens.Authenticate(liveRaw)
	s.ErrorIs(err, services.ErrTokenInvalid)
}

// Touch stamps last_used_at (M14-1).
func (s *ApiTokenServiceTestSuite) TestTouchStampsLastUsedAt() {
	raw, token, err := s.tokens.Create(s.owner, s.team, "CI", nil)
	s.Nil(err)

	loaded, _, err := s.tokens.Authenticate(raw)
	s.Nil(err)
	s.Nil(loaded.LastUsedAt)

	s.tokens.Touch(loaded)

	var stored models.ApiToken
	s.Nil(facades.Orm().Query().Where("id", token.ID).FirstOrFail(&stored))
	s.NotNil(stored.LastUsedAt)
}

// Acceptance M14-1: removing a member revokes their tokens for that team (I15).
func (s *ApiTokenServiceTestSuite) TestRevokeOnRemoval() {
	member := s.user("Citra")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: s.team.ID, UserID: member.ID,
		Role: services.RoleAdmin,
	}))

	raw, _, err := s.tokens.Create(member, s.team, "CI", nil)
	s.Nil(err)

	s.Nil(s.teams.RemoveMember(s.owner, s.team, member))
	_, _, err = s.tokens.Authenticate(raw)
	s.ErrorIs(err, services.ErrTokenInvalid)
}

// Leaving a team revokes the leaver's tokens too (I15).
func (s *ApiTokenServiceTestSuite) TestRevokeOnLeave() {
	member := s.user("Citra")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{
		TeamID: s.team.ID, UserID: member.ID,
		Role: services.RoleAdmin,
	}))

	raw, _, err := s.tokens.Create(member, s.team, "CI", nil)
	s.Nil(err)

	s.Nil(s.teams.LeaveTeam(member, s.team))
	_, _, err = s.tokens.Authenticate(raw)
	s.ErrorIs(err, services.ErrTokenInvalid)
}

// Team deletion clears its tokens (M14-1).
func (s *ApiTokenServiceTestSuite) TestTeamDeletionClearsTokens() {
	_, token, err := s.tokens.Create(s.owner, s.team, "CI", nil)
	s.Nil(err)

	s.Nil(s.teams.DeleteTeam(s.owner, s.team))

	count, err := facades.Orm().Query().Model(&models.ApiToken{}).Where("team_id", s.team.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), count)
	s.NotZero(token.ID)
}

// Acceptance M14-1: the 401 body keeps the §4.7 shape.
func (s *ApiTokenServiceTestSuite) TestErrorBodyShape() {
	body := support.APIErrorBody("unauthorized", "Invalid or expired API token.", nil)
	s.Equal(map[string]any{
		"error": map[string]any{"message": "Invalid or expired API token.", "code": "unauthorized"},
	}, body)

	body = support.APIErrorBody("validation_failed", "The given data was invalid.", map[string]string{"name": "required"})
	s.Equal(map[string]any{
		"error": map[string]any{
			"message": "The given data was invalid.",
			"code":    "validation_failed",
			"details": map[string]string{"name": "required"},
		},
	}, body)
}

func (s *ApiTokenServiceTestSuite) membership(user *models.User) models.TeamUser {
	var row models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", s.team.ID).Where("user_id", user.ID).FirstOrFail(&row))

	return row
}

func (s *ApiTokenServiceTestSuite) user(name string) *models.User {
	user := &models.User{Name: name, Email: strings.ToLower(name) + "@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

// Touch writes only last_used_at, at most once a minute, and never writes a
// stale revoked_at back over a revoke that happened during the request.
func (s *ApiTokenServiceTestSuite) TestTouchIsThrottledAndKeepsRevocation() {
	raw, _, err := s.tokens.Create(s.owner, s.team, "CI", nil)
	s.Nil(err)
	stale, _, err := s.tokens.Authenticate(raw)
	s.Nil(err)

	// Revoked by someone else while this request holds the old row.
	_, err = facades.Orm().Query().Model(&models.ApiToken{}).Where("id", stale.ID).Update("revoked_at", carbon.NewDateTime(carbon.Now()))
	s.Nil(err)
	s.tokens.Touch(stale)

	var fresh models.ApiToken
	s.Nil(facades.Orm().Query().Where("id", stale.ID).First(&fresh))
	s.NotNil(fresh.RevokedAt, "touch must not un-revoke")
	s.NotNil(fresh.LastUsedAt)

	// A second touch within the minute writes nothing.
	first := fresh.LastUsedAt.ToDateTimeString()
	_, err = facades.Orm().Query().Model(&models.ApiToken{}).Where("id", stale.ID).Update("last_used_at", carbon.NewDateTime(carbon.Now().SubSeconds(30)))
	s.Nil(err)
	s.Nil(facades.Orm().Query().Where("id", stale.ID).First(&fresh))
	s.tokens.Touch(&fresh)
	var after models.ApiToken
	s.Nil(facades.Orm().Query().Where("id", stale.ID).First(&after))
	s.NotEqual(first, "")
	s.Equal(fresh.LastUsedAt.ToDateTimeString(), after.LastUsedAt.ToDateTimeString())
}
