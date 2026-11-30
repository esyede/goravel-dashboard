package controllers

import (
	"io/fs"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

type LegalController struct {
	settings *services.SettingsService
}

func NewLegalController() *LegalController {
	return &LegalController{settings: services.NewSettingsService()}
}

// Terms renders the public terms page (§6, D15, M13-1).
func (r *LegalController) Terms(ctx http.Context) http.Response {
	return r.render(ctx, "terms")
}

// Privacy renders the public privacy page (§6, D15, M13-1).
func (r *LegalController) Privacy(ctx http.Context) http.Response {
	return r.render(ctx, "privacy")
}

// render serves one legal page with the locale content from resources/views/legal.
func (r *LegalController) render(ctx http.Context, name string) http.Response {
	p := views.NewPage(ctx)
	p.Title = p.T("ui.footer." + name)

	return views.Render(ctx, http.StatusOK, views.Legal(p, readLegalPage(name, p.Locale)))
}

// readLegalPage loads resources/views/legal/{name}.{locale}.tmpl (en fallback).
func readLegalPage(name, locale string) string {
	raw, err := fs.ReadFile(support.Assets, "resources/views/legal/"+name+"."+locale+".tmpl")
	if err != nil {
		raw, err = fs.ReadFile(support.Assets, "resources/views/legal/"+name+".en.tmpl")
		if err != nil {
			return ""
		}
	}

	return string(raw)
}
