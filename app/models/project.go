package models

import (
	"github.com/goravel/framework/database/orm"
)

type Project struct {
	orm.Model
	TeamID      uint
	Name        string
	Description *string
}
