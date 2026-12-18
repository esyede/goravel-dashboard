package models

import (
	"strings"

	"github.com/goravel/framework/database/orm"
	"github.com/goravel/framework/support/carbon"
)

type Admin struct {
	orm.Model
	Name            string
	Email           string
	AccessRole      string `gorm:"default:platform"`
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

func ValidAdminAccessRole(role string) bool {
	switch role {
	case "platform", "kyc", "billing", "backup":
		return true
	}
	return false
}

func (a *Admin) IsPlatformOperator() bool {
	return a.AccessRole == "platform"
}

func (a *Admin) Section() (feature, path, label, icon string) {
	switch a.AccessRole {
	case "kyc":
		return "kyc", "/admin/kyc", "ui.admin.kyc", "id-card"
	case "billing":
		return "billing", "/admin/billing/invoices", "ui.admin.billing_invoices", "file-text-o"
	case "backup":
		return "backup", "/admin/backups", "ui.admin.backups", "archive"
	}
	return "", "", "", ""
}

func (a *Admin) CanAccess(method, path string) bool {
	if a.IsPlatformOperator() {
		return true
	}
	switch path {
	case "/admin", "/admin/dashboard", "/admin/logout", "/admin/settings/two-factor":
		return true
	}
	if strings.HasPrefix(path, "/admin/settings/two-factor/") {
		return true
	}
	switch a.AccessRole {
	case "kyc":
		return path == "/admin/kyc" || strings.HasPrefix(path, "/admin/kyc/")
	case "billing":
		return path == "/admin/billing/invoices" || strings.HasPrefix(path, "/admin/billing/invoices/")
	case "backup":
		if path == "/admin/backups" {
			return method == "GET" || method == "HEAD" || method == "POST"
		}
		parts := strings.Split(strings.TrimPrefix(path, "/admin/backups/"), "/")
		return len(parts) == 2 && parts[1] == "download" && (method == "GET" || method == "HEAD")
	}
	return false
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
	// SqlAccess lets the token run read-only SQL (sql_query, describe_tables).
	SqlAccess bool `gorm:"column:sql_access"`
}

func (AdminMcpToken) TableName() string {
	return "admin_mcp_tokens"
}
