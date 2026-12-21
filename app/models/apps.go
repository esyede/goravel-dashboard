package models

import (
	"github.com/goravel/framework/support/carbon"
)

// TeamApp is an application a team switched on (services/applications.go).
type TeamApp struct {
	ID        uint `gorm:"primaryKey"`
	TeamID    uint
	App       string
	EnabledBy *uint
	CreatedAt *carbon.DateTime `gorm:"autoCreateTime"`
}

func (TeamApp) TableName() string {
	return "team_apps"
}

// Note is a note of the Notes app. Body is sanitized editor HTML.
type Note struct {
	ID     uint `gorm:"primaryKey"`
	TeamID uint
	// UserID is the author; nil once their account is deleted.
	UserID    *uint
	Title     string
	Body      string
	PinnedAt  *carbon.DateTime
	UpdatedBy *uint
	CreatedAt *carbon.DateTime `gorm:"autoCreateTime"`
	UpdatedAt *carbon.DateTime `gorm:"autoUpdateTime"`
}

func (Note) TableName() string {
	return "notes"
}

// Task is a to-do of the Tasks app.
type Task struct {
	ID          uint `gorm:"primaryKey"`
	TeamID      uint
	Title       string
	Description *string
	Priority    string // low | normal | high
	AssigneeID  *uint
	CreatedBy   *uint
	// DueOn is the calendar day, YYYY-MM-DD (see the migration).
	DueOn         *string
	DueNotifiedAt *carbon.DateTime
	CompletedAt   *carbon.DateTime
	CompletedBy   *uint
	CreatedAt     *carbon.DateTime `gorm:"autoCreateTime"`
	UpdatedAt     *carbon.DateTime `gorm:"autoUpdateTime"`
}

func (Task) TableName() string {
	return "tasks"
}

// Reminder is a scheduled message of the Reminders app.
type Reminder struct {
	ID     uint `gorm:"primaryKey"`
	TeamID uint
	// UserID is the author; a "me" reminder goes to them alone.
	UserID    *uint
	Title     string
	Note      *string
	Audience  string // me | team
	Frequency string // once | daily | weekly | monthly
	Timezone  string
	StartsAt  *carbon.DateTime
	// NextRunAt is nil once it went out for the last time or was stopped.
	NextRunAt  *carbon.DateTime
	LastSentAt *carbon.DateTime
	CreatedAt  *carbon.DateTime `gorm:"autoCreateTime"`
	UpdatedAt  *carbon.DateTime `gorm:"autoUpdateTime"`
}

func (Reminder) TableName() string {
	return "reminders"
}
