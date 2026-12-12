package models

import "github.com/goravel/framework/support/carbon"

// AdminAlert is one alert sent to the admins: what went wrong and how often.
type AdminAlert struct {
	ID        uint `gorm:"primaryKey"`
	Kind      string
	Count     uint64
	CreatedAt *carbon.DateTime `gorm:"autoCreateTime"`
}

func (AdminAlert) TableName() string {
	return "admin_alerts"
}

// QueueHeartbeat is the test job last sent to a queue, and when a worker
// ran it.
type QueueHeartbeat struct {
	ID         uint `gorm:"primaryKey"`
	Connection string
	Queue      string
	SentAt     *carbon.DateTime
	SeenAt     *carbon.DateTime
}

func (QueueHeartbeat) TableName() string {
	return "queue_heartbeats"
}
