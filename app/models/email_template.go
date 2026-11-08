package models

import (
	"github.com/goravel/framework/database/orm"
)

// EmailTemplate is one locale variant of a mail template (§5, D16).
// The file default stays authoritative until is_customized flips to true (I18).
type EmailTemplate struct {
	orm.Model
	Key          string
	Locale       string
	Subject      string
	BodyHTML     string `gorm:"column:body_html"`
	IsCustomized bool   `gorm:"column:is_customized"`
}
