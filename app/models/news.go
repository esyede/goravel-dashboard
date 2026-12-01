package models

import (
	"github.com/goravel/framework/support/carbon"
)

// News is one announcement for members (see the migration). PublishedAt nil
// is a draft; a time in the future is scheduled.
type News struct {
	ID          uint `gorm:"primaryKey"`
	Title       string
	Body        string
	Format      string // text | html (see services/news_html.go)
	PublishedAt *carbon.DateTime
	Views       uint
	NotifiedAt  *carbon.DateTime // members were notified (nil = not yet)
	CreatedBy   *uint
	CreatedAt   *carbon.DateTime `gorm:"autoCreateTime"`
	UpdatedAt   *carbon.DateTime `gorm:"autoUpdateTime"`
}

func (News) TableName() string {
	return "news"
}

// NewsRead marks that a member opened an article (counted once per member).
type NewsRead struct {
	ID        uint `gorm:"primaryKey"`
	NewsID    uint
	UserID    uint
	CreatedAt *carbon.DateTime `gorm:"autoCreateTime"`
}

func (NewsRead) TableName() string {
	return "news_reads"
}
