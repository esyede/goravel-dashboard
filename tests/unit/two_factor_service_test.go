package unit

import (
	"strings"
	"testing"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type TwoFactorServiceTestSuite struct {
	suite.Suite
	tests.TestCase
	twoFactor *services.TwoFactorService
	user      *models.User
}

func TestTwoFactorServiceTestSuite(t *testing.T) {
	suite.Run(t, new(TwoFactorServiceTestSuite))
}

func (s *TwoFactorServiceTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.twoFactor = services.NewTwoFactorService()

	s.user = &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Budi", Email: "budi@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(s.user))
}

// enable arms 2FA and returns the recovery codes plus the raw TOTP secret.
func (s *TwoFactorServiceTestSuite) enable() ([]string, string) {
	secret, _, err := s.twoFactor.Setup(s.user, s.user.Email)
	s.Nil(err)

	// Confirm on the oldest step of the window so later tests can use "now" (I16).
	code, err := totp.GenerateCode(secret, time.Now().Add(-30*time.Second))
	s.Nil(err)

	codes, err := s.twoFactor.Confirm(s.user, code)
	s.Nil(err)

	return codes, secret
}

func (s *TwoFactorServiceTestSuite) code(secret string, at time.Time) string {
	value, err := totp.GenerateCode(secret, at)
	s.Nil(err)

	return value
}

// Acceptance: the TOTP window is ±1 step.
func (s *TwoFactorServiceTestSuite) TestTOTPWindow() {
	_, secret := s.enable()

	for _, offset := range []time.Duration{-30, 0, 30} {
		s.resetStep()
		s.Nil(s.twoFactor.Verify(s.user, s.code(secret, time.Now().Add(offset*time.Second))), offset)
	}

	s.resetStep()
	s.ErrorIs(s.twoFactor.Verify(s.user, s.code(secret, time.Now().Add(-90*time.Second))), services.ErrTwoFactorInvalidCode)
	s.ErrorIs(s.twoFactor.Verify(s.user, "000000"), services.ErrTwoFactorInvalidCode)
}

// I16: a TOTP code (its time step) is accepted once — no replay inside the window.
func (s *TwoFactorServiceTestSuite) TestTOTPCodeIsSingleUse() {
	_, secret := s.enable()

	code := s.code(secret, time.Now())
	s.Nil(s.twoFactor.Verify(s.user, code))
	s.ErrorIs(s.twoFactor.Verify(s.user, code), services.ErrTwoFactorInvalidCode)
	s.ErrorIs(s.twoFactor.Verify(s.user, s.code(secret, time.Now().Add(-30*time.Second))), services.ErrTwoFactorInvalidCode)
	s.Nil(s.twoFactor.Verify(s.user, s.code(secret, time.Now().Add(30*time.Second))))
}

// resetStep forgets the burnt TOTP step so window edges can be probed one by one.
func (s *TwoFactorServiceTestSuite) resetStep() {
	_, err := facades.Orm().Query().Table("users").Where("id = ?", s.user.ID).Update("totp_last_step", 0)
	s.Nil(err)
}

// Acceptance: recovery codes are single-use.
func (s *TwoFactorServiceTestSuite) TestRecoveryCodeSingleUse() {
	codes, _ := s.enable()
	s.Len(codes, 8)

	s.Nil(s.twoFactor.VerifyRecovery(s.user, codes[0]))
	s.ErrorIs(s.twoFactor.VerifyRecovery(s.user, codes[0]), services.ErrTwoFactorInvalidCode)

	// The other codes still work.
	s.Nil(s.twoFactor.VerifyRecovery(s.user, codes[1]))
}

// Acceptance: the secret is encrypted at rest and round-trips (I16).
func (s *TwoFactorServiceTestSuite) TestSecretEncryptedRoundTrip() {
	secret, qr, err := s.twoFactor.Setup(s.user, s.user.Email)
	s.Nil(err)
	s.True(strings.HasPrefix(qr, "data:image/png;base64,"))

	var fresh models.User
	s.Nil(facades.Orm().Query().Where("id", s.user.ID).FirstOrFail(&fresh))
	s.NotEqual(secret, fresh.TOTPSecret)
	s.Nil(fresh.TOTPConfirmedAt)

	decrypted, err := facades.Crypt().DecryptString(fresh.TOTPSecret)
	s.Nil(err)
	s.Equal(secret, decrypted)

	// The QR only arms after a successful confirm (I16).
	_, err = s.twoFactor.Confirm(&fresh, "000000")
	s.ErrorIs(err, services.ErrTwoFactorInvalidCode)
	s.Nil(fresh.TOTPConfirmedAt)
}

// Acceptance: disabling requires a valid TOTP or recovery code (I16).
func (s *TwoFactorServiceTestSuite) TestDisableRequiresValidCode() {
	codes, secret := s.enable()

	s.ErrorIs(s.twoFactor.Disable(s.user, "000000"), services.ErrTwoFactorInvalidCode)

	var fresh models.User
	s.Nil(facades.Orm().Query().Where("id", s.user.ID).FirstOrFail(&fresh))
	s.NotNil(fresh.TOTPConfirmedAt)

	// A recovery code is accepted too — and is consumed.
	s.Nil(s.twoFactor.Disable(&fresh, codes[0]))
	s.Empty(fresh.TOTPSecret)
	s.Nil(fresh.TOTPConfirmedAt)
	s.Empty(fresh.RecoveryCodes)

	// Disabling twice reports not-enabled.
	s.ErrorIs(s.twoFactor.Disable(&fresh, s.code(secret, time.Now())), services.ErrTwoFactorNotEnabled)

	// M12-3: the user hears about it (M11 catalog).
	var row models.Notification
	s.Nil(facades.Orm().Query().Where("type", "security.2fa_disabled").FirstOrFail(&row))
	s.Equal(s.user.ID, row.UserID)
}

// Regenerating swaps the batch: old codes die, new ones work once each.
func (s *TwoFactorServiceTestSuite) TestRegenerateRecoverySwapsBatch() {
	codes, secret := s.enable()

	_, err := s.twoFactor.RegenerateRecovery(s.user, "000000")
	s.ErrorIs(err, services.ErrTwoFactorInvalidCode, "a session alone cannot mint codes")

	fresh, err := s.twoFactor.RegenerateRecovery(s.user, s.code(secret, time.Now()))
	s.Nil(err)
	s.Len(fresh, 8)

	s.ErrorIs(s.twoFactor.VerifyRecovery(s.user, codes[0]), services.ErrTwoFactorInvalidCode)
	s.Nil(s.twoFactor.VerifyRecovery(s.user, fresh[0]))
}
