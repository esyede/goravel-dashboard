package support

import (
	"encoding/json"

	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

// Notification queries live in support so both SharedProps and the services
// layer can share them (app/support cannot import app/services — dependency
// direction, M9-1).

// UnreadCount counts the user's unread notifications (I14).
func UnreadCount(user *models.User) int64 {
	if user == nil {
		return 0
	}

	count, err := facades.Orm().Query().
		Model(&models.Notification{}).
		Where("user_id", user.ID).
		WhereNull("read_at").
		Count()
	if err != nil {
		return 0
	}

	return count
}

// LatestNotifications returns the user's newest notifications (M11-2).
func LatestNotifications(user *models.User, limit int) []models.Notification {
	rows := []models.Notification{}
	if user == nil {
		return rows
	}

	if err := facades.Orm().Query().
		Where("user_id", user.ID).
		OrderByDesc("id").
		Limit(limit).
		Get(&rows); err != nil {
		return []models.Notification{}
	}

	return rows
}

// NotificationRow shapes one notification for the frontend (M11-2).
func NotificationRow(row models.Notification) map[string]any {
	created := ""
	if row.CreatedAt != nil {
		created = row.CreatedAt.ToDateTimeString()
	}

	return map[string]any{
		"id":        row.ID,
		"type":      row.Type,
		"title":     row.Title,
		"body":      row.Body,
		"data":      NotificationData(row.Data),
		"read":      row.ReadAt != nil,
		"createdAt": created,
	}
}

// NotificationData parses the data column back into an object for the client.
func NotificationData(raw models.JSON) map[string]any {
	data := map[string]any{}
	if raw == "" {
		return data
	}

	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return map[string]any{}
	}

	return data
}
