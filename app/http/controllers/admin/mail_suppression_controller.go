package admin

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// MailSuppressionController is Settings › System › Suppressed addresses:
// the addresses the mail server refused for good, which get no more mail.
type MailSuppressionController struct {
	suppressions *services.MailSuppressionService
}

func NewMailSuppressionController() *MailSuppressionController {
	return &MailSuppressionController{suppressions: services.NewMailSuppressionService()}
}

// Index lists the suppressed addresses, newest first.
func (r *MailSuppressionController) Index(ctx http.Context) http.Response {
	query := strings.TrimSpace(ctx.Request().Query("q"))
	days := support.DayRangeFrom(ctx)

	clauses, args := []string{"1 = 1"}, []any{}
	if query != "" {
		like := "%" + support.EscapeLike(query) + "%"
		clauses = append(clauses, "(LOWER(email) LIKE LOWER(?) ESCAPE '!' OR LOWER(reason) LIKE LOWER(?) ESCAPE '!')")
		args = append(args, like, like)
	}
	dayClauses, dayArgs := days.Clauses("created_at")
	clauses = append(clauses, dayClauses...)
	args = append(args, dayArgs...)
	where := strings.Join(clauses, " AND ")

	total, err := facades.Orm().Query().Table("mail_suppressions").Where(where, args...).Count()
	if err != nil {
		return views.RenderFailure(ctx, "count mail_suppressions", err)
	}
	page, lastPage, offset, perPage := support.Paginate(ctx, total)

	var found []struct {
		ID        uint
		Email     string
		Reason    string
		CreatedAt *carbon.DateTime
	}
	if err := facades.Orm().Query().Table("mail_suppressions").Select("id", "email", "reason", "created_at").
		Where(where, args...).OrderByDesc("id").Limit(perPage).Offset(offset).Get(&found); err != nil {
		return views.RenderFailure(ctx, "get mail_suppressions", err)
	}

	data := views.SuppressionsData{
		Query: query, Days: days,
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/mail-suppressions", Query: url.Values{
			"q": {query}, "from": {days.From}, "to": {days.To},
		}, PerPage: perPage},
	}
	for _, row := range found {
		data.Rows = append(data.Rows, views.SuppressionRow{
			ID: row.ID, Email: row.Email, Reason: row.Reason, SuppressedAt: support.AdminStamp(row.CreatedAt, "Y-m-d H:i"),
		})
	}

	p := views.NewAdminPage(ctx)
	p.Title = p.T("admin.suppressions.title")
	p.Subtitle = p.T("admin.suppressions.subtitle")
	p.Crumbs = []views.Crumb{
		{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"},
		{Label: p.T("ui.admin.settings_system"), Href: "/admin/settings"},
		{Label: p.Title},
	}

	return views.Render(ctx, http.StatusOK, views.AdminSuppressions(p, data))
}

// Destroy takes an address off the list: mail goes there again.
func (r *MailSuppressionController) Destroy(ctx http.Context) http.Response {
	id, err := strconv.ParseUint(ctx.Request().Route("suppression"), 10, 64)
	if err != nil {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	email, err := r.suppressions.Remove(uint(id))
	if errors.Is(err, services.ErrSuppressionNotFound) {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if err != nil {
		facades.Log().Error(fmt.Sprintf("mail suppression remove: %v", err))
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, "/admin/mail-suppressions")
	}

	if err := services.Log(ctx, "admin.mail_suppression_removed", "", nil, nil, map[string]any{"email": email}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
	support.FlashSuccess(ctx, "admin.suppressions.removed")

	return ctx.Response().Redirect(http.StatusFound, "/admin/mail-suppressions")
}
