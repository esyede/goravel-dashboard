package models

import (
	"strings"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/support/carbon"
)

// ActivityLog is one append-only audit row (§5). Rows are never updated.
type ActivityLog struct {
	ID          uint `gorm:"primaryKey"`
	ActorType   string
	ActorID     *uint
	TeamID      *uint
	Action      string
	Category    string // ActivityCategory(Action), indexed for the category filters
	SubjectType string
	SubjectID   *uint
	Properties  JSON             `gorm:"column:properties"`
	IP          string           `gorm:"column:ip"`
	UserAgent   string           `gorm:"column:user_agent"`
	CreatedAt   *carbon.DateTime `gorm:"autoCreateTime"`
}

// ActivityCategory is the part of an action before its first dot ("auth"
// for "auth.login"; the action itself when it has none).
func ActivityCategory(action string) string {
	category, _, _ := strings.Cut(action, ".")

	return category
}

// DispatchesEvents fills the category of every new row from its action, so
// no writer can store one without it.
func (r *ActivityLog) DispatchesEvents() map[orm.EventType]func(orm.Event) error {
	return map[orm.EventType]func(orm.Event) error{
		orm.EventCreating: func(event orm.Event) error {
			if action, ok := event.GetAttribute("action").(string); ok {
				event.SetAttribute("category", ActivityCategory(action))
			}

			return nil
		},
	}
}
