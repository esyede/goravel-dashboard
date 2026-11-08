package models

import (
	"github.com/goravel/framework/support/carbon"
)

type AuthToken struct {
	ID        uint `gorm:"primaryKey"`
	UserID    *uint
	Email     string
	Purpose   string
	TokenHash string
	ExpiresAt *carbon.DateTime
	UsedAt    *carbon.DateTime
	CreatedAt *carbon.DateTime `gorm:"autoCreateTime"`
}
