package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/goravel/framework/contracts/database/orm"
	translationcontract "github.com/goravel/framework/contracts/translation"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// ErrNotificationNotFound is returned for missing rows and rows of other users.
var ErrNotificationNotFound = errors.New("notification.not_found")

// Notification catalog types (M11-1): invite.received, invite.accepted,
// member.joined, member.removed, member.left, permissions.changed,
// team.deleted, security.email_changed. Reserved, not wired here:
// security.2fa_disabled (M12-2), security.api_token_created (M14-3).
// Lang text lives in lang/{locale}/notification.json under the type key.

type NotificationService struct {
}

func NewNotificationService() *NotificationService {
	return &NotificationService{}
}

// Notify stores one user-scoped notification (I14). data is stored as JSON
// (e.g. {"url": "/teams/1/dashboard"} for the inbox deep link).
func (r *NotificationService) Notify(user *models.User, notificationType, title, body string, data map[string]any) error {
	return r.notifyIn(facades.Orm().Query(), user, notificationType, title, body, data)
}

func (r *NotificationService) notifyIn(query orm.Query, user *models.User, notificationType, title, body string, data map[string]any) error {
	if user == nil {
		return fmt.Errorf("notification: %w", ErrNotificationNotFound)
	}

	payload := models.JSON("")
	if len(data) > 0 {
		raw, err := json.Marshal(data)
		if err != nil {
			return fmt.Errorf("encode notification data: %w", err)
		}
		payload = models.JSON(raw)
	}

	row := models.Notification{
		UserID: user.ID,
		Type:   notificationType,
		Title:  title,
		Body:   body,
		Data:   payload,
	}
	if err := query.Create(&row); err != nil {
		return fmt.Errorf("create notification: %w", err)
	}

	return nil
}

// NotifyText renders the catalog text in the recipient's locale and stores it.
func (r *NotificationService) NotifyText(user *models.User, notificationType string, replaces map[string]string, data map[string]any) error {
	return r.notifyTextIn(facades.Orm().Query(), user, notificationType, replaces, data)
}

func (r *NotificationService) notifyTextIn(query orm.Query, user *models.User, notificationType string, replaces map[string]string, data map[string]any) error {
	option := translationcontract.Option{Locale: user.Locale, Replace: replaces}
	lang := facades.Lang(context.Background())

	return r.notifyIn(query, user, notificationType,
		lang.Get("notification."+notificationType+".title", option),
		lang.Get("notification."+notificationType+".body", option),
		data)
}

// MarkRead marks one of the user's notifications read and returns it (I14).
// Rows of other users are indistinguishable from missing rows.
func (r *NotificationService) MarkRead(user *models.User, id uint) (*models.Notification, error) {
	var row models.Notification
	if user == nil {
		return nil, ErrNotificationNotFound
	}

	if err := facades.Orm().Query().
		Where("id", id).Where("user_id", user.ID).
		FirstOrFail(&row); err != nil {
		return nil, ErrNotificationNotFound
	}

	if row.ReadAt == nil {
		row.ReadAt = carbon.NewDateTime(carbon.Now())
		if _, err := facades.Orm().Query().Model(&models.Notification{}).Where("id", row.ID).Update("read_at", row.ReadAt); err != nil {
			return nil, fmt.Errorf("mark notification read: %w", err)
		}
	}

	return &row, nil
}

// MarkAllRead marks every unread notification of the user read.
func (r *NotificationService) MarkAllRead(user *models.User) error {
	if user == nil {
		return nil
	}

	if _, err := facades.Orm().Query().Table("notifications").
		Where("user_id = ? AND read_at IS NULL", user.ID).
		Update("read_at", carbon.NewDateTime(carbon.Now())); err != nil {
		return fmt.Errorf("mark notifications read: %w", err)
	}

	return nil
}

// UnreadCount counts the user's unread notifications (I14).
func (r *NotificationService) UnreadCount(user *models.User) int64 {
	return support.UnreadCount(user)
}

// notify fires a catalog notification without failing the triggering action.
// While the notifications feature is off nothing is stored (the action itself
// still happens).
func notify(user *models.User, notificationType string, replaces map[string]string, data map[string]any) {
	if !FeatureEnabled(nil, FeatureNotifications) {
		return
	}

	if err := NewNotificationService().NotifyText(user, notificationType, replaces, data); err != nil {
		facades.Log().Error(fmt.Sprintf("notification %s: %v", notificationType, err))
	}
}

// userByID resolves a notification recipient, nil when missing.
func userByID(id uint) *models.User {
	var user models.User
	if err := facades.Orm().Query().Where("id", id).FirstOrFail(&user); err != nil {
		return nil
	}

	return &user
}
