package admin

import (
	"net/url"
	"slices"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// MailLogController is Logs › Email: every mail the app sent and what
// became of it.
type MailLogController struct{}

func NewMailLogController() *MailLogController {
	return &MailLogController{}
}

// Index lists the mail log, newest first.
func (r *MailLogController) Index(ctx http.Context) http.Response {
	query := strings.TrimSpace(ctx.Request().Query("q"))
	status := ctx.Request().Query("status")
	if !slices.Contains(services.MailStatuses, status) {
		status = ""
	}
	days := support.DayRangeFrom(ctx)

	clauses, args := []string{"1 = 1"}, []any{}
	if query != "" {
		like := "%" + support.EscapeLike(query) + "%"
		clauses = append(clauses, "(LOWER(recipient) LIKE LOWER(?) ESCAPE '!' OR LOWER(subject) LIKE LOWER(?) ESCAPE '!' OR LOWER(template) LIKE LOWER(?) ESCAPE '!')")
		args = append(args, like, like, like)
	}
	if status != "" {
		clauses = append(clauses, "status = ?")
		args = append(args, status)
	}
	dayClauses, dayArgs := days.Clauses("created_at")
	clauses = append(clauses, dayClauses...)
	args = append(args, dayArgs...)
	where := strings.Join(clauses, " AND ")

	total, err := facades.Orm().Query().Model(&models.MailLog{}).Where(where, args...).Count()
	if err != nil {
		return views.RenderFailure(ctx, "count MailLog", err)
	}
	page, lastPage, offset, perPage := support.Paginate(ctx, total)
	var found []models.MailLog
	if err := facades.Orm().Query().Where(where, args...).OrderByDesc("id").Limit(perPage).Offset(offset).Find(&found); err != nil {
		return views.RenderFailure(ctx, "find rows", err)
	}

	data := views.MailLogsData{
		Query: query, Status: status, Days: days,
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/mail-logs", Query: url.Values{
			"q": {query}, "status": {status}, "from": {days.From}, "to": {days.To},
		}, PerPage: perPage},
	}
	for _, row := range found {
		entry := views.MailLogRow{
			ID: row.ID, Recipient: row.Recipient, Subject: row.Subject, Template: row.Template, Status: row.Status,
			Attempts: row.Attempts, SentAt: support.AdminStamp(row.SentAt, "Y-m-d H:i"),
			CreatedAt: support.AdminStamp(row.CreatedAt, "Y-m-d H:i"),
		}
		if row.Error != nil {
			entry.Error = *row.Error
		}
		data.Rows = append(data.Rows, entry)
	}

	p := views.NewAdminPage(ctx)
	p.Title = p.T("admin.mail_logs.title")
	p.Subtitle = p.T("admin.mail_logs.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.Title}}

	return views.Render(ctx, http.StatusOK, views.AdminMailLogs(p, data))
}
