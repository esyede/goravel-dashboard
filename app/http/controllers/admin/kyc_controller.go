package admin

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// KYCController is the admin review queue for identity verification.
type KYCController struct {
	kyc *services.KYCService
}

func NewKYCController() *KYCController {
	return &KYCController{kyc: services.NewKYCService()}
}

// Index lists submissions: newest first, pending by default. Approving,
// rejecting and the details are dialogs on the list.
func (r *KYCController) Index(ctx http.Context) http.Response {
	status := ctx.Request().Query("status", "pending")
	if status != "all" && status != models.KYCPending && status != models.KYCApproved && status != models.KYCRejected {
		status = "pending"
	}
	query := strings.TrimSpace(ctx.Request().Query("q"))
	days := support.DayRangeFrom(ctx)

	clauses, args := []string{"1 = 1"}, []any{}
	if status != "all" {
		clauses = append(clauses, "k.status = ?")
		args = append(args, status)
	}
	if query != "" {
		like := "%" + support.EscapeLike(query) + "%"
		clauses = append(clauses, "(LOWER(u.email) LIKE LOWER(?) ESCAPE '!' OR LOWER(u.name) LIKE LOWER(?) ESCAPE '!')")
		args = append(args, like, like)
	}
	dayClauses, dayArgs := days.Clauses("k.created_at")
	clauses = append(clauses, dayClauses...)
	args = append(args, dayArgs...)
	where := strings.Join(clauses, " AND ")

	total, err := facades.Orm().Query().Table("kyc_submissions k").Join("JOIN users u ON u.id = k.user_id").Where(where, args...).Count()
	if err != nil {
		return views.RenderFailure(ctx, "count kyc_submissions k", err)
	}
	page, lastPage, offset, perPage := support.Paginate(ctx, total)

	var found []struct {
		ID              uint
		UserID          uint
		Name            string
		Email           string
		Status          string
		CreatedAt       *carbon.DateTime
		ReviewedAt      *carbon.DateTime
		Reviewer        *string
		RejectionReason *string
	}
	if err := facades.Orm().Query().Table("kyc_submissions k").Join("JOIN users u ON u.id = k.user_id").
		Join("LEFT JOIN admins a ON a.id = k.reviewed_by").
		Select("k.id", "k.user_id", "u.name", "u.email", "k.status", "k.created_at", "k.reviewed_at", "a.name AS reviewer", "k.rejection_reason").
		Where(where, args...).OrderByDesc("k.id").Limit(perPage).Offset(offset).Get(&found); err != nil {
		return views.RenderFailure(ctx, "get kyc_submissions k", err)
	}

	statusParam := status // pending is the default: keep it out of the URL
	if status == models.KYCPending {
		statusParam = ""
	}
	p := views.NewAdminPage(ctx)
	data := views.KYCIndexData{
		Reasons: r.kyc.RejectionReasons(ctx, p.T("admin.kyc.default_reasons")),
		Status:  status, Query: query, Days: days,
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/kyc", Query: url.Values{
			"status": {statusParam}, "q": {query}, "from": {days.From}, "to": {days.To},
		}, PerPage: perPage},
	}
	for _, row := range found {
		data.Rows = append(data.Rows, views.KYCListRow{
			ID: row.ID, UserID: row.UserID, Name: row.Name, Email: row.Email, Status: row.Status,
			SubmittedAt: support.AdminStamp(row.CreatedAt, "Y-m-d H:i"), ReviewedAt: support.AdminStamp(row.ReviewedAt, "Y-m-d H:i"),
			Reviewer: deref(row.Reviewer), Note: deref(row.RejectionReason),
		})
	}

	p.Title = p.T("admin.kyc.title")
	p.Subtitle = p.T("admin.kyc.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.Title}}

	return views.Render(ctx, http.StatusOK, views.AdminKYCIndex(p, data))
}

// File streams a decrypted document or selfie, never cached.
func (r *KYCController) File(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	kind := ctx.Request().Route("kind")
	if !ok || (kind != "document" && kind != "selfie") {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	data, mime, err := r.kyc.File(row, kind)
	if err != nil {
		facades.Log().Error("kyc file: " + err.Error())
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if err := services.Log(ctx, "admin.kyc_file_viewed", "kyc", &row.ID, nil, map[string]any{"file": kind}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	return ctx.Response().
		Header("Cache-Control", "no-store").
		Header("X-Content-Type-Options", "nosniff").
		Header("Content-Disposition", fmt.Sprintf(`inline; filename="kyc-%d-%s"`, row.ID, kind)).
		Data(http.StatusOK, mime, data)
}

// Approve accepts a pending submission.
func (r *KYCController) Approve(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	return r.review(ctx, row, r.kyc.Approve(support.Admin(ctx), row), "kyc.approved", nil, "admin.kyc.approved")
}

// Reject declines a pending submission; the reason (one of the listed
// ones, or "other" with other_reason) is required and shown to the member.
func (r *KYCController) Reject(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	reason := strings.TrimSpace(ctx.Request().Input("reason"))
	if reason == "other" {
		reason = strings.TrimSpace(ctx.Request().Input("other_reason"))
	}
	if reason == "" || utf8.RuneCountInString(reason) > 1000 {
		support.FlashError(ctx, "admin.kyc.reason_required")
		return r.back(ctx)
	}

	return r.review(ctx, row, r.kyc.Reject(support.Admin(ctx), row, reason), "kyc.rejected", map[string]any{"reason": reason}, "admin.kyc.rejected")
}

func (r *KYCController) review(ctx http.Context, row *models.KycSubmission, err error, action string, props map[string]any, flash string) http.Response {
	if errors.Is(err, services.ErrKYCNotPending) {
		support.FlashError(ctx, "admin.kyc.not_pending")
		return r.back(ctx)
	}
	if err != nil {
		facades.Log().Error("kyc review: " + err.Error())
		support.FlashError(ctx, "app.errors.server")
		return r.back(ctx)
	}

	if err := services.Log(ctx, action, "kyc", &row.ID, nil, props); err != nil {
		facades.Log().Error("activity log: " + err.Error())
	}
	support.FlashSuccess(ctx, flash)

	return r.back(ctx)
}

// back returns to the list the dialog was opened on, with its filters.
func (r *KYCController) back(ctx http.Context) http.Response {
	list := "/admin/kyc"
	if referer, err := url.Parse(ctx.Request().Header("Referer")); err == nil && referer.Path == list && referer.RawQuery != "" {
		list += "?" + referer.RawQuery
	}

	return ctx.Response().Redirect(http.StatusFound, list)
}

func (r *KYCController) find(ctx http.Context) (*models.KycSubmission, bool) {
	id, err := strconv.ParseUint(ctx.Request().Route("kyc"), 10, 64)
	if err != nil {
		return nil, false
	}
	row, err := r.kyc.Find(uint(id))

	return row, err == nil
}
