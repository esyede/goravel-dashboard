package models

import (
	"github.com/goravel/framework/database/orm"
)

type TeamUser struct {
	orm.Model
	TeamID uint
	UserID uint
	Role   string
}

// TableName maps to the singular pivot table name from §5.
func (TeamUser) TableName() string {
	return "team_user"
}
