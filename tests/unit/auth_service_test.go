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

func (s *AuthServiceTestSuite) TestRequestSignupLinkStoresTheName() {
	_, err := s.auth.RequestSignupLink("New@Example.com", "  Ayu ")
	s.Nil(err)

	var token models.AuthToken
	s.Nil(facades.Orm().Query().Where("email", "new@example.com").FirstOrFail(&token))
	s.Equal(services.PurposeSignup, token.Purpose)
	s.Require().NotNil(token.Name)
	s.Equal("Ayu", *token.Name)
}

func (s *AuthServiceTestSuite) TestSignupLinkRegisters() {
	raw, err := s.auth.RequestSignupLink("new@example.com", "Ayu")
	s.Nil(err)

	user, isNew, err := s.auth.ConsumeMagicLink(raw, "id")
	s.Nil(err)
	s.True(isNew)
	s.Equal("new@example.com", user.Email)
	s.Equal("id", user.Locale)
	s.Equal("Ayu", user.Name)
	s.NotNil(user.TermsAcceptedAt)
	s.NotNil(user.EmailVerifiedAt)
	s.NotNil(user.LastLoginAt)
	// The account and its team commit together.
	team := services.TeamOf(&user)
	s.Require().NotNil(team)
	s.True(services.IsOwner(team, &user))

	_, _, err = s.auth.ConsumeMagicLink(raw, "en")
	s.Equal(services.ErrInvalidLink, err)

	rawTwo, err := s.auth.RequestMagicLink("new@example.com")
	s.Nil(err)
	same, isNew, err := s.auth.ConsumeMagicLink(rawTwo, "en")
	s.Nil(err)
	s.False(isNew)
	s.Equal(user.ID, same.ID)
}

// A login link never makes an account; it stays unused.
func (s *AuthServiceTestSuite) TestLoginLinkNeverRegisters() {
	raw, err := s.auth.RequestMagicLink("stranger@example.com")
	s.Nil(err)

	_, _, err = s.auth.ConsumeMagicLink(raw, "en")
	s.Equal(services.ErrInvalidLink, err)

	total, err := facades.Orm().Query().Model(&models.User{}).Count()
	s.Nil(err)
	s.Equal(int64(0), total)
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

	_, _, err = s.auth.ConsumeMagicLink(raw, "en")
	s.Equal(services.ErrInvalidLink, err)
}

func (s *AuthServiceTestSuite) TestConsumeReusedToken() {
	raw, err := s.auth.RequestSignupLink("reuse@example.com", "Reuse")
	s.Nil(err)

	_, _, err = s.auth.ConsumeMagicLink(raw, "en")
	s.Nil(err)

	_, _, err = s.auth.ConsumeMagicLink(raw, "en")
	s.Equal(services.ErrInvalidLink, err)
}

func (s *AuthServiceTestSuite) TestConsumeUnknownToken() {
	_, _, err := s.auth.ConsumeMagicLink("deadbeef", "en")
	s.Equal(services.ErrInvalidLink, err)
}

func (s *AuthServiceTestSuite) TestUnknownEmailCreatesAccountExactlyOnce() {
	rawOne, err := s.auth.RequestSignupLink("once@example.com", "Once")
	s.Nil(err)
	rawTwo, err := s.auth.RequestSignupLink("ONCE@example.com", "Once")
	s.Nil(err)

	userOne, _, err := s.auth.ConsumeMagicLink(rawOne, "en")
	s.Nil(err)
	userTwo, _, err := s.auth.ConsumeMagicLink(rawTwo, "en")
	s.Nil(err)
	s.Equal(userOne.ID, userTwo.ID)

	total, err := facades.Orm().Query().Model(&models.User{}).Where("email", "once@example.com").Count()
	s.Nil(err)
	s.Equal(int64(1), total)
}

// An invitee gets no team of their own on sign-up: they join by link (D3).
func (s *AuthServiceTestSuite) TestRegistrationOfAnInviteeCreatesNoTeam() {
	owner := &models.User{Email: "owner@example.com", Name: "Owner", Locale: "en", TermsAcceptedAt: carbon.NewDateTime(carbon.Now())}
	s.Nil(facades.Orm().Query().Create(owner))
	team, err := services.NewTeamService().CreateTeam(owner, "Acme")
	s.Require().Nil(err)
	_, err = services.NewInvitationService().Invite(owner, team, "personal@example.com", services.RoleEditor)
	s.Require().Nil(err)

	raw, err := s.auth.RequestSignupLink("personal@example.com", "Personal")
	s.Nil(err)
	user, isNew, err := s.auth.ConsumeMagicLink(raw, "en")
	s.Nil(err)
	s.True(isNew)
	s.Nil(services.TeamOf(&user))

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

	_, _, err = s.auth.ConsumeMagicLink(raw, "en")
	s.Equal(services.ErrSuspended, err)
}

func (s *AuthServiceTestSuite) TestConsumeVerifiesExistingUser() {
	s.Nil(facades.Orm().Query().Create(&models.User{Email: "old@example.com", Locale: "en"}))

	raw, err := s.auth.RequestMagicLink("old@example.com")
	s.Nil(err)

	user, isNew, err := s.auth.ConsumeMagicLink(raw, "en")
	s.Nil(err)
	s.False(isNew)
	s.NotNil(user.EmailVerifiedAt)
	s.NotNil(user.LastLoginAt)
}

func (s *AuthServiceTestSuite) TestLoginLinkCannotFollowAnEmailToAnotherAccount() {
	original := models.User{Name: "Original", Email: "member@saas.test"}
	s.Require().NoError(facades.Orm().Query().Create(&original))
	raw, err := s.auth.RequestMagicLink(original.Email)
	s.Require().NoError(err)

	_, err = facades.Orm().Query().Model(&models.User{}).Where("id", original.ID).Update("email", "moved@saas.test")
	s.Require().NoError(err)
	s.Require().NoError(facades.Orm().Query().Create(&models.User{Name: "Replacement", Email: original.Email}))

	_, _, err = s.auth.ConsumeMagicLink(raw, "en")
	s.ErrorIs(err, services.ErrInvalidLink)
}
