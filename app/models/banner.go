package models

import (
	"github.com/goravel/framework/support/carbon"
)

// Banner is one slide of the member dashboard carousel (see the migration).
type Banner struct {
	ID        uint `gorm:"primaryKey"`
	Title     string
	LinkURL   *string `gorm:"column:link_url"`
	ImageFile string
	ImageMime string
	SortOrder int
	IsActive  bool
	CreatedAt *carbon.DateTime `gorm:"autoCreateTime"`
	UpdatedAt *carbon.DateTime `gorm:"autoUpdateTime"`
}

func (Banner) TableName() string {
	return "banners"
}
