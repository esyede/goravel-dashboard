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

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

const kycPerPage = 25

// KYCController is the admin review queue for identity verification.
type KYCController struct {
	kyc *services.KYCService
}

func NewKYCController() *KYCController {
	return &KYCController{kyc: services.NewKYCService()}
}

// Index lists submissions: newest first, pending by default.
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

	total, _ := facades.Orm().Query().Table("kyc_submissions k").Join("JOIN users u ON u.id = k.user_id").Where(where, args...).Count()
	lastPage := max(1, int((total+kycPerPage-1)/kycPerPage))
	page, _ := strconv.Atoi(ctx.Request().Query("page"))
	page = min(max(page, 1), lastPage)

	var found []struct {
		ID         uint
		UserID     uint
		Name       string
		Email      string
		Status     string
		CreatedAt  *carbon.DateTime
		ReviewedAt *carbon.DateTime
	}
	_ = facades.Orm().Query().Table("kyc_submissions k").Join("JOIN users u ON u.id = k.user_id").
		Select("k.id", "k.user_id", "u.name", "u.email", "k.status", "k.created_at", "k.reviewed_at").
		Where(where, args...).OrderByDesc("k.id").Limit(kycPerPage).Offset((page - 1) * kycPerPage).Get(&found)

	statusParam := status // pending is the default: keep it out of the URL
	if status == models.KYCPending {
		statusParam = ""
	}
	data := views.KYCIndexData{
		Status: status, Query: query, Days: days,
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: "/admin/kyc", Query: url.Values{
			"status": {statusParam}, "q": {query}, "from": {days.From}, "to": {days.To},
		}},
	}
	for _, row := range found {
		data.Rows = append(data.Rows, views.KYCListRow{
			ID: row.ID, UserID: row.UserID, Name: row.Name, Email: row.Email, Status: row.Status,
			SubmittedAt: support.FormatTime(row.CreatedAt, "Y-m-d H:i"), ReviewedAt: support.FormatTime(row.ReviewedAt, "Y-m-d H:i"),
		})
	}

	p := views.NewAdminPage(ctx)
	p.Title = p.T("admin.kyc.title")
	p.Subtitle = p.T("admin.kyc.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.Title}}

	return views.Render(ctx, http.StatusOK, views.AdminKYCIndex(p, data))
}

// Show is one submission: data, both images and the review actions.
func (r *KYCController) Show(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}

	var user models.User
	_ = facades.Orm().Query().Where("id", row.UserID).First(&user)
	detail := views.KYCDetail{
		ID: row.ID, UserID: row.UserID, UserName: user.Name, Email: user.Email, Status: row.Status,
		SubmittedAt: support.FormatTime(row.CreatedAt, "Y-m-d H:i"), ReviewedAt: support.FormatTime(row.ReviewedAt, "Y-m-d H:i"),
		Previous: r.previousCount(row),
	}
	if row.RejectionReason != nil {
		detail.Reason = *row.RejectionReason
	}
	if row.ReviewedBy != nil {
		var admin models.Admin
		if err := facades.Orm().Query().Where("id", *row.ReviewedBy).First(&admin); err == nil {
			detail.ReviewedBy = admin.Name
		}
	}

	p := views.NewAdminPage(ctx)
	p.Title = p.Tf("admin.kyc.show_title", map[string]string{"name": detail.Display()})
	p.Crumbs = []views.Crumb{
		{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"},
		{Label: p.T("admin.kyc.title"), Href: "/admin/kyc"},
		{Label: detail.Display()},
	}

	return views.Render(ctx, http.StatusOK, views.AdminKYCShow(p, detail))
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

// Reject declines a pending submission; the reason is required and shown to
// the member.
func (r *KYCController) Reject(ctx http.Context) http.Response {
	row, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	reason := strings.TrimSpace(ctx.Request().Input("reason"))
	if reason == "" || len(reason) > 1000 {
		support.FlashErrors(ctx, map[string]string{"reason": "admin.kyc.reason_required"})
		return ctx.Response().Redirect(http.StatusFound, fmt.Sprintf("/admin/kyc/%d", row.ID))
	}

	return r.review(ctx, row, r.kyc.Reject(support.Admin(ctx), row, reason), "kyc.rejected", map[string]any{"reason": reason}, "admin.kyc.rejected")
}

func (r *KYCController) review(ctx http.Context, row *models.KycSubmission, err error, action string, props map[string]any, flash string) http.Response {
	target := fmt.Sprintf("/admin/kyc/%d", row.ID)
	if errors.Is(err, services.ErrKYCNotPending) {
		support.FlashError(ctx, "admin.kyc.not_pending")
		return ctx.Response().Redirect(http.StatusFound, target)
	}
	if err != nil {
		facades.Log().Error("kyc review: " + err.Error())
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, target)
	}

	if err := services.Log(ctx, action, "kyc", &row.ID, nil, props); err != nil {
		facades.Log().Error("activity log: " + err.Error())
	}
	support.FlashSuccess(ctx, flash)

	return ctx.Response().Redirect(http.StatusFound, target)
}

// previousCount is how many earlier submissions the same user made.
func (r *KYCController) previousCount(row *models.KycSubmission) int64 {
	count, _ := facades.Orm().Query().Model(&models.KycSubmission{}).Where("user_id", row.UserID).Where("id < ?", row.ID).Count()

	return count
}

func (r *KYCController) find(ctx http.Context) (*models.KycSubmission, bool) {
	id, err := strconv.ParseUint(ctx.Request().Route("kyc"), 10, 64)
	if err != nil {
		return nil, false
	}
	row, err := r.kyc.Find(uint(id))

	return row, err == nil
}
