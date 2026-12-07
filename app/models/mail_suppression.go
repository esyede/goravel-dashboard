package models

import (
	"github.com/goravel/framework/support/carbon"
)

// MailSuppression is an address no mail is sent to: the mail server refused
// it for good (services.MailSuppressionService).
type MailSuppression struct {
	ID        uint `gorm:"primaryKey"`
	Email     string
	Reason    string
	CreatedAt *carbon.DateTime `gorm:"autoCreateTime"`
}
