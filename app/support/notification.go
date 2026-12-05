package support

import (
	"encoding/json"
	"fmt"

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

// NotificationBell is the header bell in one query: the newest `limit`
// notifications plus the unread count as a scalar subquery on each row
// (no rows means nothing unread either). The subquery names the user
// instead of the outer row, so it is counted once, not once per row.
func NotificationBell(user *models.User, limit int) ([]models.Notification, int64) {
	if user == nil {
		return nil, 0
	}

	var rows []struct {
		models.Notification
		Unread int64
	}
	if err := facades.Orm().Query().Table("notifications").
		Select("notifications.*", fmt.Sprintf("(SELECT COUNT(*) FROM notifications u WHERE u.user_id = %d AND u.read_at IS NULL) AS unread", user.ID)).
		Where("user_id", user.ID).OrderByDesc("id").Limit(limit).Get(&rows); err != nil || len(rows) == 0 {
		return nil, 0
	}

	out := make([]models.Notification, len(rows))
	for i := range rows {
		out[i] = rows[i].Notification
	}

	return out, rows[0].Unread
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
