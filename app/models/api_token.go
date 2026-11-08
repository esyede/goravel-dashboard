package models

import (
	"github.com/goravel/framework/support/carbon"
)

// ApiToken is one team-scoped Bearer credential (§5, D13, I15).
// Only the SHA-256 hash is stored; the raw value is shown once.
type ApiToken struct {
	ID         uint `gorm:"primaryKey"`
	UserID     uint
	TeamID     uint
	Name       string
	TokenHash  string `gorm:"column:token_hash"`
	LastUsedAt *carbon.DateTime
	ExpiresAt  *carbon.DateTime
	RevokedAt  *carbon.DateTime
	CreatedAt  *carbon.DateTime `gorm:"autoCreateTime"`
}
