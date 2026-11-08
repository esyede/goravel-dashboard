package models

import (
	"github.com/goravel/framework/support/carbon"
)

type AdminAuthToken struct {
	ID        uint `gorm:"primaryKey"`
	AdminID   *uint
	Email     string
	TokenHash string
	ExpiresAt *carbon.DateTime
	UsedAt    *carbon.DateTime
	CreatedAt *carbon.DateTime `gorm:"autoCreateTime"`
}
