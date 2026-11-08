package models

import (
	"github.com/goravel/framework/database/orm"
)

type Team struct {
	orm.Model
	Name    string
	OwnerID uint
	Owner   *User   `gorm:"foreignKey:OwnerID"`
	Members []*User `gorm:"many2many:team_user;foreignKey:ID;joinForeignKey:TeamID;References:ID;joinReferences:UserID"`
}
