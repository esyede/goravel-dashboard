package controllers

import (
	"net/url"
	"slices"
	"strconv"

	"github.com/goravel/framework/contracts/database/orm"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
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

	days := support.DayRangeFrom(ctx)
	state := ctx.Request().Query("state")
	if state != "unread" && state != "read" {
		state = ""
	}
	category := ctx.Request().Query("type")
	if !slices.Contains(views.NotificationCategories, category) {
		category = ""
	}
	scope := func() orm.Query {
		query := facades.Orm().Query().Model(&models.Notification{}).Where("user_id", user.ID)
		clauses, args := days.Clauses("created_at")
		for i, clause := range clauses {
			query = query.Where(clause, args[i])
		}
		switch state {
		case "unread":
			query = query.WhereNull("read_at")
		case "read":
			query = query.WhereNotNull("read_at")
		}
		if category != "" {
			// Types are "<category>.<event>"; the category is a fixed word.
			query = query.Where("type LIKE ?", category+".%")
		}

		return query
	}
	total, err := scope().Count()
	if err != nil {
		total = 0
	}
	page, lastPage, offset, perPage := support.Paginate(ctx, total)

	var rows []models.Notification
	_ = scope().
		OrderByDesc("id").
		Offset(offset).
		Limit(perPage).
		Get(&rows)

	items := make([]views.InboxItem, 0, len(rows))
	for _, row := range rows {
		item := views.InboxItem{ID: row.ID, Title: row.Title, Body: row.Body, Read: row.ReadAt != nil, Type: row.Type}
		if row.CreatedAt != nil {
			item.Created = support.StampTime(support.Zone(ctx), row.CreatedAt, "Y-m-d H:i:s")
		}
		items = append(items, item)
	}

	p := views.NewPage(ctx)
	p.Title = p.T("notifications.title")
	p.Subtitle = p.T("notifications.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.account.label")}, {Label: p.Title}}

	return views.Render(ctx, contractshttp.StatusOK, views.NotificationsIndex(p, items, views.InboxFilters{Days: days, State: state, Type: category}, views.Pager{
		Page: page, LastPage: lastPage, Total: total, Base: "/notifications",
		Query: url.Values{"from": {days.From}, "to": {days.To}, "state": {state}, "type": {category}}, PerPage: perPage,
	}))
}

// Read marks one notification read and follows its deep link when present (§6).
func (r *NotificationController) Read(ctx contractshttp.Context) contractshttp.Response {
	id, _ := strconv.Atoi(ctx.Request().Route("notification"))

	row, err := r.notifications.MarkRead(support.User(ctx), uint(id))
	if err != nil {
		// Missing rows and rows of other users look the same (I14).
		return views.MemberErrorPage(ctx, contractshttp.StatusNotFound)
	}

	if url, ok := support.NotificationData(row.Data)["url"].(string); ok && support.LocalPath(url) {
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
