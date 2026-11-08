package models

import (
	"github.com/goravel/framework/database/orm"
	"github.com/goravel/framework/support/carbon"
)

type TeamInvitation struct {
	orm.Model
	TeamID      uint
	Email       string
	Permissions JSON `gorm:"column:permissions"`
	TokenHash   string
	InvitedBy   uint
	ExpiresAt   *carbon.DateTime
	AcceptedAt  *carbon.DateTime
}
