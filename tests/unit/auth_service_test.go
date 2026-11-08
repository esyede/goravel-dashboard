package unit

import (
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/tests"
)

type AuthServiceTestSuite struct {
	suite.Suite
	tests.TestCase
	auth *services.AuthService
}

func TestAuthServiceTestSuite(t *testing.T) {
	suite.Run(t, new(AuthServiceTestSuite))
}

func (s *AuthServiceTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
}

func (s *AuthServiceTestSuite) TestRequestMagicLinkStoresHashedToken() {
	raw, err := s.auth.RequestMagicLink("AYU@Example.COM ")
	s.Nil(err)
	s.NotEmpty(raw)

	var token models.AuthToken
	s.Nil(facades.Orm().Query().Where("email", "ayu@example.com").FirstOrFail(&token))
	s.Equal(services.PurposeLogin, token.Purpose)
	s.Empty(token.UsedAt)
	s.NotNil(facades.Orm().Query().Where("token_hash", raw).FirstOrFail(&models.AuthToken{}))
}

func (s *AuthServiceTestSuite) TestConsumeValidTokenAutoRegisters() {
	raw, err := s.auth.RequestMagicLink("new@example.com")
	s.Nil(err)

	user, isNew, err := s.auth.ConsumeMagicLink(raw)
	s.Nil(err)
	s.True(isNew)
	s.Equal("new@example.com", user.Email)
	s.Equal("en", user.Locale)
	s.Equal("", user.Name)
	s.NotNil(user.EmailVerifiedAt)
	s.NotNil(user.LastLoginAt)

	same, isNew, err := s.auth.ConsumeMagicLink(raw)
	s.Equal(services.ErrInvalidLink, err)

	rawTwo, err := s.auth.RequestMagicLink("new@example.com")
	s.Nil(err)
	same, isNew, err = s.auth.ConsumeMagicLink(rawTwo)
	s.Nil(err)
	s.False(isNew)
	s.Equal(user.ID, same.ID)
}

func (s *AuthServiceTestSuite) TestConsumeExpiredToken() {
	raw, hash, err := support.GenerateToken()
	s.Nil(err)

	s.Nil(facades.Orm().Query().Create(&models.AuthToken{
		Email:     "late@example.com",
		Purpose:   services.PurposeLogin,
		TokenHash: hash,
		ExpiresAt: carbon.NewDateTime(carbon.Now().AddMinutes(-1)),
	}))

	_, _, err = s.auth.ConsumeMagicLink(raw)
	s.Equal(services.ErrInvalidLink, err)
}

func (s *AuthServiceTestSuite) TestConsumeReusedToken() {
	raw, err := s.auth.RequestMagicLink("reuse@example.com")
	s.Nil(err)

	_, _, err = s.auth.ConsumeMagicLink(raw)
	s.Nil(err)

	_, _, err = s.auth.ConsumeMagicLink(raw)
	s.Equal(services.ErrInvalidLink, err)
}

func (s *AuthServiceTestSuite) TestConsumeUnknownToken() {
	_, _, err := s.auth.ConsumeMagicLink("deadbeef")
	s.Equal(services.ErrInvalidLink, err)
}

func (s *AuthServiceTestSuite) TestUnknownEmailCreatesAccountExactlyOnce() {
	rawOne, err := s.auth.RequestMagicLink("once@example.com")
	s.Nil(err)
	rawTwo, err := s.auth.RequestMagicLink("ONCE@example.com")
	s.Nil(err)

	userOne, _, err := s.auth.ConsumeMagicLink(rawOne)
	s.Nil(err)
	userTwo, _, err := s.auth.ConsumeMagicLink(rawTwo)
	s.Nil(err)
	s.Equal(userOne.ID, userTwo.ID)

	total, err := facades.Orm().Query().Model(&models.User{}).Where("email", "once@example.com").Count()
	s.Nil(err)
	s.Equal(int64(1), total)
}

func (s *AuthServiceTestSuite) TestAutoRegistrationCreatesPersonalTeam() {
	raw, err := s.auth.RequestMagicLink("personal@example.com")
	s.Nil(err)

	user, _, err := s.auth.ConsumeMagicLink(raw)
	s.Nil(err)

	var team models.Team
	s.Nil(facades.Orm().Query().Where("owner_id", user.ID).FirstOrFail(&team))
	s.Equal("Personal", team.Name)
	s.Equal(user.ID, team.OwnerID)
	s.Equal(team.ID, user.CurrentTeamID)

	var member models.TeamUser
	s.Nil(facades.Orm().Query().Where("team_id", team.ID).Where("user_id", user.ID).FirstOrFail(&member))
	s.True(services.ParsePermissions(member.Permissions).Can("manage_projects"))

	rawTwo, err := s.auth.RequestMagicLink("personal@example.com")
	s.Nil(err)
	_, _, err = s.auth.ConsumeMagicLink(rawTwo)
	s.Nil(err)

	total, err := facades.Orm().Query().Model(&models.Team{}).Count()
	s.Nil(err)
	s.Equal(int64(1), total)
}

func (s *AuthServiceTestSuite) TestConsumeRejectsSuspendedUser() {
	s.Nil(facades.Orm().Query().Create(&models.User{
		Email:       "banned@example.com",
		Locale:      "en",
		SuspendedAt: carbon.NewDateTime(carbon.Now()),
	}))

	raw, err := s.auth.RequestMagicLink("banned@example.com")
	s.Nil(err)

	_, _, err = s.auth.ConsumeMagicLink(raw)
	s.Equal(services.ErrSuspended, err)
}

func (s *AuthServiceTestSuite) TestConsumeVerifiesExistingUser() {
	s.Nil(facades.Orm().Query().Create(&models.User{Email: "old@example.com", Locale: "en"}))

	raw, err := s.auth.RequestMagicLink("old@example.com")
	s.Nil(err)

	user, isNew, err := s.auth.ConsumeMagicLink(raw)
	s.Nil(err)
	s.False(isNew)
	s.NotNil(user.EmailVerifiedAt)
	s.NotNil(user.LastLoginAt)
}
