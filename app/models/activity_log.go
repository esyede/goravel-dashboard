package models

import (
	"github.com/goravel/framework/support/carbon"
)

// ActivityLog is one append-only audit row (§5). Rows are never updated.
type ActivityLog struct {
	ID          uint `gorm:"primaryKey"`
	ActorType   string
	ActorID     *uint
	TeamID      *uint
	Action      string
	SubjectType string
	SubjectID   *uint
	Properties  JSON             `gorm:"column:properties"`
	IP          string           `gorm:"column:ip"`
	UserAgent   string           `gorm:"column:user_agent"`
	CreatedAt   *carbon.DateTime `gorm:"autoCreateTime"`
}
