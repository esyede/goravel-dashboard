package models

import (
	"github.com/goravel/framework/support/carbon"
)

// Notification is one user-scoped in-app message (§5, D12, I14).
// Append-only except read_at.
type Notification struct {
	ID        uint `gorm:"primaryKey"`
	UserID    uint
	Type      string
	Title     string
	Body      string
	Data      JSON `gorm:"column:data"`
	ReadAt    *carbon.DateTime
	CreatedAt *carbon.DateTime `gorm:"autoCreateTime"`
}
