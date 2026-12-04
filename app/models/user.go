package models

import (
	"github.com/goravel/framework/database/orm"
	"github.com/goravel/framework/support/carbon"
)

type User struct {
	orm.Model
	Name   string
	Email  string
	Locale string
	// Timezone is the member's display timezone (IANA); "" follows the app.
	Timezone        string
	CurrentTeamID   uint
	EmailVerifiedAt *carbon.DateTime
	LastLoginAt     *carbon.DateTime
	SuspendedAt     *carbon.DateTime
	TermsAcceptedAt *carbon.DateTime
	TOTPSecret      string `gorm:"column:totp_secret"`
	TOTPConfirmedAt *carbon.DateTime
	// Read-only for the ORM: only TwoFactorService moves it, atomically (I16).
	TOTPLastStep  int64 `gorm:"column:totp_last_step;->"`
	RecoveryCodes JSON  `gorm:"column:recovery_codes"`
	// Read-only for the ORM: set once by BillingService.StartTrial.
	TrialUsedAt *carbon.DateTime `gorm:"column:trial_used_at;->"`
}

// TOTPState exposes the 2FA columns to services.TwoFactorAccount (M12-1).
func (u *User) TOTPState() (string, *carbon.DateTime, JSON) {
	return u.TOTPSecret, u.TOTPConfirmedAt, u.RecoveryCodes
}

// SetTOTPState writes the 2FA columns (M12-1).
func (u *User) SetTOTPState(secret string, confirmedAt *carbon.DateTime, codes JSON) {
	u.TOTPSecret = secret
	u.TOTPConfirmedAt = confirmedAt
	u.RecoveryCodes = codes
}
