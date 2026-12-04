package controllers

import (
	"errors"
	"os"
	"strconv"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/translation"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// KYCController is the member side of identity verification: the status
// page and the upload form (ID document photo + selfie holding it; feature "kyc").
type KYCController struct {
	kyc *services.KYCService
}

func NewKYCController() *KYCController {
	return &KYCController{kyc: services.NewKYCService()}
}

// Show renders the member's KYC status and, when they may submit, the form.
func (r *KYCController) Show(ctx http.Context) http.Response {
	return views.Render(ctx, http.StatusOK, views.KYCPage(r.page(ctx), r.state(support.User(ctx)), map[string]string{}))
}

// Store checks both uploads and saves a pending submission.
func (r *KYCController) Store(ctx http.Context) http.Response {
	user := support.User(ctx)
	state := r.state(user)
	if !state.CanSubmit() {
		support.FlashError(ctx, "kyc.errors.already_active")
		return ctx.Response().Redirect(http.StatusFound, "/settings/kyc")
	}

	errs := map[string]string{}
	document := r.upload(ctx, "document", errs)
	selfie := r.upload(ctx, "selfie", errs)
	if len(errs) > 0 {
		return r.invalid(ctx, state, errs)
	}

	row, err := r.kyc.Submit(user, services.KYCInput{Document: document, Selfie: selfie})
	if errors.Is(err, services.ErrKYCAlreadyActive) {
		support.FlashError(ctx, "kyc.errors.already_active")
		return ctx.Response().Redirect(http.StatusFound, "/settings/kyc")
	}
	if err != nil {
		facades.Log().Error("kyc submit: " + err.Error())
		errs["document"] = facades.Lang(ctx).Get("app.errors.server")
		return r.invalid(ctx, state, errs)
	}

	if err := services.Log(ctx, "kyc.submitted", "kyc", &row.ID, nil, nil); err != nil {
		facades.Log().Error("activity log: " + err.Error())
	}
	support.FlashSuccess(ctx, "kyc.submitted")

	return ctx.Response().Redirect(http.StatusFound, "/settings/kyc")
}

// upload reads one file field and checks it; a problem lands in errs.
func (r *KYCController) upload(ctx http.Context, field string, errs map[string]string) []byte {
	problem := "kyc.errors.file_required"
	var data []byte
	if file, err := ctx.Request().File(field); err == nil && file != nil {
		if data, err = os.ReadFile(file.File()); err == nil {
			_, problem = services.SniffKYCFile(field, data)
		}
	}
	if problem != "" {
		errs[field] = facades.Lang(ctx).Get(problem, translation.Option{Replace: map[string]string{"max": strconv.Itoa(services.KYCMaxFileBytes() >> 20)}})
		return nil
	}

	return data
}

// invalid answers 422: htmx swaps only the form, a plain request gets the
// page (files must be chosen again either way).
func (r *KYCController) invalid(ctx http.Context, state views.KYCState, errs map[string]string) http.Response {
	p := r.page(ctx)
	if views.IsHtmx(ctx) {
		return views.Render(ctx, http.StatusUnprocessableEntity, views.KYCFormFragment(p, errs))
	}

	return views.Render(ctx, http.StatusUnprocessableEntity, views.KYCPage(p, state, errs))
}

// state is what the page shows: the latest submission, if any.
func (r *KYCController) state(user *models.User) views.KYCState {
	row := r.kyc.Latest(user)
	if row == nil {
		return views.KYCState{Status: "none"}
	}

	state := views.KYCState{
		Status:      row.Status,
		SubmittedAt: support.StampTime(support.UserZone(user), row.CreatedAt, "Y-m-d H:i"),
		ReviewedAt:  support.StampTime(support.UserZone(user), row.ReviewedAt, "Y-m-d H:i"),
	}
	if row.RejectionReason != nil {
		state.Reason = *row.RejectionReason
	}

	return state
}

func (r *KYCController) page(ctx http.Context) *views.Page {
	p := views.NewPage(ctx)
	p.Title = p.T("kyc.title")
	p.Subtitle = p.T("kyc.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.account.label")}, {Label: p.Title}}

	return p
}
