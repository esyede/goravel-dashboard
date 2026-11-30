package models

import (
	"github.com/goravel/framework/support/carbon"
)

// UserDevice is one member sign-in (see the user_devices migration).
type UserDevice struct {
	ID              uint `gorm:"primaryKey"`
	UserID          uint
	Browser         string
	OS              string `gorm:"column:os"`
	Fingerprint     string
	UserAgent       string
	IP              string `gorm:"column:ip"`
	RevokeTokenHash *string
	LastSeenAt      *carbon.DateTime
	RevokedAt       *carbon.DateTime
	TrustedUntil    *carbon.DateTime
	CreatedAt       *carbon.DateTime `gorm:"autoCreateTime"`
	UpdatedAt       *carbon.DateTime `gorm:"autoUpdateTime"`
}

func (UserDevice) TableName() string {
	return "user_devices"
}
