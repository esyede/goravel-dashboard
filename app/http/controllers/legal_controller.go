package controllers

import (
	"os"
	"path/filepath"

	"github.com/goravel/framework/contracts/http"
	frameworksupport "github.com/goravel/framework/support"
	inertia "github.com/romsar/gonertia/v3"

	app "goravel/app/http"
	"goravel/app/services"
	"goravel/app/support"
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
	locale := support.ResolveLocale(ctx, r.settings.String(ctx, "app.default_locale"))

	return app.NewInertiaResponse(ctx, "legal/"+name, inertia.Props{
		"content": readLegalPage(name, locale),
	})
}

// readLegalPage loads resources/views/legal/{name}.{locale}.tmpl (en fallback).
func readLegalPage(name, locale string) string {
	dir := filepath.Join(frameworksupport.RelativePath, "resources", "views", "legal")

	raw, err := os.ReadFile(filepath.Join(dir, name+"."+locale+".tmpl"))
	if err != nil {
		raw, err = os.ReadFile(filepath.Join(dir, name+".en.tmpl"))
		if err != nil {
			return ""
		}
	}

	return string(raw)
}
