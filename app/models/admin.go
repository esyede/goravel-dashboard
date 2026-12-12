package models

import (
	"github.com/goravel/framework/database/orm"
	"github.com/goravel/framework/support/carbon"
)

type Admin struct {
	orm.Model
	Name            string
	Email           string
	Locale          string
	EmailVerifiedAt *carbon.DateTime
	LastLoginAt     *carbon.DateTime
	SuspendedAt     *carbon.DateTime
	TOTPSecret      string `gorm:"column:totp_secret"`
	TOTPConfirmedAt *carbon.DateTime
	// Read-only for the ORM: only TwoFactorService moves it, atomically (I16).
	TOTPLastStep  int64 `gorm:"column:totp_last_step;->"`
	RecoveryCodes JSON  `gorm:"column:recovery_codes"`
}

// TOTPState exposes the 2FA columns to services.TwoFactorAccount (M12-1).
func (a *Admin) TOTPState() (string, *carbon.DateTime, JSON) {
	return a.TOTPSecret, a.TOTPConfirmedAt, a.RecoveryCodes
}

// SetTOTPState writes the 2FA columns (M12-1).
func (a *Admin) SetTOTPState(secret string, confirmedAt *carbon.DateTime, codes JSON) {
	a.TOTPSecret = secret
	a.TOTPConfirmedAt = confirmedAt
	a.RecoveryCodes = codes
}

// AdminMcpToken is a token an admin gave an AI client to read the panel
// over MCP. Only the SHA-256 hash is stored; the raw value is shown once.
type AdminMcpToken struct {
	ID         uint `gorm:"primaryKey"`
	AdminID    uint
	Name       string
	TokenHash  string `gorm:"column:token_hash"`
	LastUsedAt *carbon.DateTime
	ExpiresAt  *carbon.DateTime
	CreatedAt  *carbon.DateTime `gorm:"autoCreateTime"`
}

func (AdminMcpToken) TableName() string {
	return "admin_mcp_tokens"
}
