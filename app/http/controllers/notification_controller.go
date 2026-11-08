package controllers

import (
	"strconv"
	"strings"

	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	inertia "github.com/romsar/gonertia/v3"

	app "goravel/app/http"
	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

type NotificationController struct {
	notifications *services.NotificationService
}

func NewNotificationController() *NotificationController {
	return &NotificationController{
		notifications: services.NewNotificationService(),
	}
}

// Index lists the user's own notifications (§6, I14, M11-2).
func (r *NotificationController) Index(ctx contractshttp.Context) contractshttp.Response {
	user := support.User(ctx)

	var rows []models.Notification
	_ = facades.Orm().Query().
		Where("user_id", user.ID).
		OrderByDesc("id").
		Get(&rows)

	items := make([]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, support.NotificationRow(row))
	}

	// The page prop is named "inbox": a page-level "notifications" would
	// override the shared notifications block (unread + bell preview).
	return app.NewInertiaResponse(ctx, "notifications/index", inertia.Props{
		"inbox": items,
	})
}

// Read marks one notification read and follows its deep link when present (§6).
func (r *NotificationController) Read(ctx contractshttp.Context) contractshttp.Response {
	id, _ := strconv.Atoi(ctx.Request().Route("notification"))

	row, err := r.notifications.MarkRead(support.User(ctx), uint(id))
	if err != nil {
		// Missing rows and rows of other users look the same (I14).
		return app.NewInertiaError(ctx, contractshttp.StatusNotFound)
	}

	if url, ok := support.NotificationData(row.Data)["url"].(string); ok && strings.HasPrefix(url, "/") {
		return ctx.Response().Redirect(contractshttp.StatusFound, url)
	}

	return ctx.Response().Redirect(contractshttp.StatusFound, "/notifications")
}

// ReadAll marks every unread notification of the user read (§6).
func (r *NotificationController) ReadAll(ctx contractshttp.Context) contractshttp.Response {
	if err := r.notifications.MarkAllRead(support.User(ctx)); err != nil {
		support.FlashError(ctx, "app.errors.server")
	}

	return ctx.Response().Redirect(contractshttp.StatusFound, "/notifications")
}
