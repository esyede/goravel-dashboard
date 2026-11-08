package models

import (
	"github.com/goravel/framework/database/orm"
)

// Setting is one whitelisted runtime setting row (§5, D10, I12). Values are
// JSON scalars (strings and "true"/"false" booleans).
type Setting struct {
	orm.Model
	Key   string
	Value JSON `gorm:"column:value"`
	Group string
}
