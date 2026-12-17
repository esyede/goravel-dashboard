package controllers

import (
	"github.com/goravel/framework/contracts/http"

	"goravel/app/services"
	"goravel/app/views"
)

type SiteController struct{}

func (SiteController) Home(ctx http.Context) http.Response {
	p := views.NewPage(ctx)
	settings := services.NewSettingsService()
	data := views.SiteData{
		FAQVisible: settings.Bool(ctx, services.SiteFAQVisible),
		SignupOpen: settings.Bool(ctx, "auth.signup_enabled"),
	}
	if data.FAQVisible {
		data.Questions = services.SiteQuestions(ctx, p.Locale)
		data.Questions = data.Questions[:min(3, len(data.Questions))]
	}
	data.Action, data.ActionKey = "/login", "auth.login.title"
	if p.UserEmail != "" {
		data.Action, data.ActionKey = "/dashboard", "site.hero.open_workspace"
	} else if data.SignupOpen {
		data.Action, data.ActionKey = "/register", "site.hero.start"
	}
	return views.Render(ctx, http.StatusOK, views.SiteHome(p, data))
}

func (SiteController) FAQ(ctx http.Context) http.Response {
	settings := services.NewSettingsService()
	if !settings.Bool(ctx, services.SiteFAQVisible) {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	p := views.NewPage(ctx)
	p.Title = p.T("site.faq.title")
	return views.Render(ctx, http.StatusOK, views.SiteFAQ(p, views.SiteData{
		FAQVisible: true, SignupOpen: settings.Bool(ctx, "auth.signup_enabled"), Questions: services.SiteQuestions(ctx, p.Locale),
		SupportEmail: settings.String(ctx, "app.support_email"),
	}))
}
