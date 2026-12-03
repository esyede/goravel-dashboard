package models

import (
	"github.com/goravel/framework/support/carbon"
)

// Passkey is one WebAuthn credential of a user or an admin (see the
// passkeys migration).
type Passkey struct {
	ID           uint `gorm:"primaryKey"`
	UserID       *uint
	AdminID      *uint
	Name         string
	CredentialID string
	Credential   string
	LastUsedAt   *carbon.DateTime
	CreatedAt    *carbon.DateTime `gorm:"autoCreateTime"`
	UpdatedAt    *carbon.DateTime `gorm:"autoUpdateTime"`
}

func (Passkey) TableName() string {
	return "passkeys"
}
