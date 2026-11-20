package admin

import (
	"fmt"
	"strconv"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	inertia "github.com/romsar/gonertia/v3"

	app "goravel/app/http"
	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

type EmailTemplateController struct {
	mail *services.MailService
}

func NewEmailTemplateController() *EmailTemplateController {
	return &EmailTemplateController{
		mail: services.NewMailService(),
	}
}

// Index lists every template key × locale with its customized flag (§6, M10-3).
func (r *EmailTemplateController) Index(ctx http.Context) http.Response {
	var rows []models.EmailTemplate
	_ = facades.Orm().Query().OrderBy("key").OrderBy("locale").Get(&rows)

	templates := make([]any, 0, len(rows))
	for _, row := range rows {
		templates = append(templates, map[string]any{
			"id":         row.ID,
			"key":        row.Key,
			"locale":     row.Locale,
			"customized": row.IsCustomized,
			"subject":    row.Subject,
		})
	}

	return app.NewInertiaResponse(ctx, "admin/email-templates/index", inertia.Props{
		"templates": templates,
	})
}

// Show renders the editor with the effective template and a layout preview (M10-3).
func (r *EmailTemplateController) Show(ctx http.Context) http.Response {
	row, ok := r.findTemplate(ctx)
	if !ok {
		return app.NewInertiaError(ctx, http.StatusNotFound)
	}

	subject, body, err := r.mail.Effective(row.Key, row.Locale)
	if err != nil {
		return app.NewInertiaError(ctx, http.StatusNotFound)
	}

	preview, err := r.mail.Preview(row.Key, row.Locale, sampleTemplateData())
	if err != nil {
		return app.NewInertiaError(ctx, http.StatusInternalServerError)
	}

	return app.NewInertiaResponse(ctx, "admin/email-templates/show", inertia.Props{
		"template": map[string]any{
			"id":           row.ID,
			"key":          row.Key,
			"locale":       row.Locale,
			"subject":      subject,
			"bodyHtml":     body,
			"customized":   row.IsCustomized,
			"placeholders": services.Placeholders(row.Key),
		},
		"preview": preview,
	})
}

// Update stores the edited template and marks it customized (D16, I18).
func (r *EmailTemplateController) Update(ctx http.Context) http.Response {
	row, ok := r.findTemplate(ctx)
	if !ok {
		return app.NewInertiaError(ctx, http.StatusNotFound)
	}

	subject := ctx.Request().Input("subject")
	body := ctx.Request().Input("body_html")

	if subject == "" || body == "" {
		errors := map[string]string{}
		if subject == "" {
			errors["subject"] = "admin.emailTemplates.errors.subject_required"
		}
		if body == "" {
			errors["body"] = "admin.emailTemplates.errors.body_required"
		}
		support.FlashErrors(ctx, errors)
		return ctx.Response().Redirect(http.StatusFound, r.showPath(row))
	}

	row.Subject = subject
	row.BodyHTML = body
	row.IsCustomized = true
	if err := facades.Orm().Query().Save(row); err != nil {
		support.FlashError(ctx, "app.errors.server")

		return ctx.Response().Redirect(http.StatusFound, r.showPath(row))
	}

	if err := services.Log(ctx, "admin.email_template_updated", "email_template", &row.ID, nil,
		map[string]any{"key": row.Key, "locale": row.Locale}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "admin.emailTemplates.updated")

	return ctx.Response().Redirect(http.StatusFound, r.showPath(row))
}

// Reset restores the file default (I18).
func (r *EmailTemplateController) Reset(ctx http.Context) http.Response {
	row, ok := r.findTemplate(ctx)
	if !ok {
		return app.NewInertiaError(ctx, http.StatusNotFound)
	}

	subject, body, err := services.ReadTemplateFile(row.Key, row.Locale)
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, r.showPath(row))
	}

	row.Subject = subject
	row.BodyHTML = body
	row.IsCustomized = false
	if err := facades.Orm().Query().Save(row); err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, r.showPath(row))
	}

	if err := services.Log(ctx, "admin.email_template_reset", "email_template", &row.ID, nil,
		map[string]any{"key": row.Key, "locale": row.Locale}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "admin.emailTemplates.reset_done")
	return ctx.Response().Redirect(http.StatusFound, r.showPath(row))
}

// Test sends the saved template to app.support_email (M10-3 acceptance).
func (r *EmailTemplateController) Test(ctx http.Context) http.Response {
	row, ok := r.findTemplate(ctx)
	if !ok {
		return app.NewInertiaError(ctx, http.StatusNotFound)
	}

	to := services.NewSettingsService().String(ctx, "app.support_email")
	if to == "" {
		support.FlashError(ctx, "admin.emailTemplates.test_no_recipient")
		return ctx.Response().Redirect(http.StatusFound, r.showPath(row))
	}

	if err := r.mail.Send(row.Key, row.Locale, to, sampleTemplateData()); err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, r.showPath(row))
	}

	support.FlashSuccess(ctx, "admin.emailTemplates.test_sent")
	return ctx.Response().Redirect(http.StatusFound, r.showPath(row))
}

// sampleTemplateData fills the whitelisted placeholders for preview/test sends.
func sampleTemplateData() map[string]string {
	return map[string]string{
		"link":  "https://example.com/sample-link",
		"team":  "Acme Inc",
		"email": "you@example.com",
	}
}

func (r *EmailTemplateController) showPath(row *models.EmailTemplate) string {
	return "/admin/email-templates/" + strconv.FormatUint(uint64(row.ID), 10)
}

// findTemplate resolves the {template} route parameter (M10-3).
func (r *EmailTemplateController) findTemplate(ctx http.Context) (*models.EmailTemplate, bool) {
	id, _ := strconv.Atoi(ctx.Request().Route("template"))

	var row models.EmailTemplate
	if id < 1 || facades.Orm().Query().Where("id", id).FirstOrFail(&row) != nil {
		return nil, false
	}

	return &row, true
}
