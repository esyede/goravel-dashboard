package admin

import (
	"encoding/json"
	"strings"

	"github.com/a-h/templ"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

const publicPagesPath = "/admin/public-pages"

type PublicPagesController struct{}

func (PublicPagesController) Index(ctx http.Context) http.Response {
	return views.Redirect(ctx, publicPagesPath+"/faq-en")
}

func (PublicPagesController) Show(ctx http.Context) http.Response {
	kind, locale, ok := publicPageSelection(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	return renderPublicPages(ctx, kind, locale, "", "")
}

func (PublicPagesController) Update(ctx http.Context) http.Response {
	kind, locale, ok := publicPageSelection(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	req := ctx.Request()
	raw := req.Input("content")
	key := "site." + kind + "." + locale
	value := ""
	if visible := req.Input("visible"); visible != "" {
		key, value = services.SiteFAQVisible, visible
	} else if kind == "faq" {
		if value, ok = services.NormalizeSiteQuestions(raw); !ok {
			return renderPublicPages(ctx, kind, locale, raw, "site.admin.invalid_faq")
		}
	} else if value, ok = services.NormalizeSiteTerms(raw); !ok {
		return renderPublicPages(ctx, kind, locale, raw, "site.admin.invalid_terms")
	}
	settings := services.NewSettingsService()
	changed := settings.String(ctx, key) != value
	visibilityRequest := key == services.SiteFAQVisible && views.IsHtmx(ctx)
	if errs := settings.Update(map[string]string{key: value}); len(errs) != 0 {
		if visibilityRequest {
			return ctx.Response().String(http.StatusUnprocessableEntity, "")
		}
		return renderPublicPages(ctx, kind, locale, raw, "ui.errors.server")
	}
	if changed {
		if err := services.Log(ctx, "admin.settings_changed", "", nil, nil, map[string]any{"keys": []string{key}}); err != nil {
			facades.Log().Error("public pages activity log: " + err.Error())
		}
	}
	action := publicPagesPath + "/" + kind + "-" + locale
	if visibilityRequest {
		p := views.NewAdminPage(ctx)
		trigger, _ := json.Marshal(map[string]any{"toast": map[string]string{"type": "success", "message": p.T("site.admin.updated")}})
		ctx.Response().Header("HX-Trigger", string(trigger))
		return views.Render(ctx, http.StatusOK, views.PublicPageVisibility(p, templ.SafeURL(action), value == "true"))
	}
	support.FlashSuccess(ctx, "site.admin.updated")
	return views.Redirect(ctx, action)
}

func publicPageSelection(ctx http.Context) (kind, locale string, ok bool) {
	kind, locale, _ = strings.Cut(ctx.Request().Route("page"), "-")
	return kind, locale, (kind == "faq" || kind == "terms") && (locale == "en" || locale == "id")
}

func renderPublicPages(ctx http.Context, kind, locale, raw, problem string) http.Response {
	p := views.NewAdminPage(ctx)
	p.Title, p.Subtitle = p.T("site.admin.title"), p.T("site.admin.subtitle")
	p.Crumbs = []views.Crumb{{Label: p.T("ui.admin.dashboard"), Href: "/admin/dashboard"}, {Label: p.Title}}
	var content string
	if kind == "faq" {
		rows := services.SiteQuestions(ctx, locale)
		var posted []services.SiteQuestion
		if raw != "" && len(raw) <= services.SiteContentLimit && json.Unmarshal([]byte(raw), &posted) == nil && len(posted) > 0 && len(posted) <= 20 {
			rows = posted
		}
		encoded, _ := json.Marshal(rows)
		content = string(encoded)
	} else {
		content = services.SiteTerms(ctx, locale)
		if problem != "" && len(raw) <= services.SiteContentLimit && raw != "" {
			content = services.SanitizeNewsHTML(raw)
		}
	}
	status := http.StatusOK
	if problem != "" {
		status = http.StatusUnprocessableEntity
	}
	return views.Render(ctx, status, views.AdminPublicPages(p, views.PublicPagesData{
		Kind: kind, Locale: locale, Content: content, Error: problem,
		FAQVisible: services.NewSettingsService().Bool(ctx, services.SiteFAQVisible),
	}))
}
