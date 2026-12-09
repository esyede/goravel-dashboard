package models

import (
	"github.com/goravel/framework/support/carbon"
)

type AuthToken struct {
	ID        uint `gorm:"primaryKey"`
	UserID    *uint
	Email     string
	Purpose   string  // login, signup or email_change
	Name      *string // the register form's name, on a signup link
	TokenHash string
	ExpiresAt *carbon.DateTime
	UsedAt    *carbon.DateTime
	CreatedAt *carbon.DateTime `gorm:"autoCreateTime"`
}
