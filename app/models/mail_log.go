package models

import "github.com/goravel/framework/support/carbon"

// MailLog is one mail the app sent, and what became of it.
type MailLog struct {
	ID        uint `gorm:"primaryKey"`
	Template  string
	Recipient string
	Subject   string
	Status    string // see services.MailStatus*
	Attempts  uint
	Error     *string
	SentAt    *carbon.DateTime
	CreatedAt *carbon.DateTime `gorm:"autoCreateTime"`
	UpdatedAt *carbon.DateTime `gorm:"autoUpdateTime"`
}

func (MailLog) TableName() string {
	return "mail_logs"
}
