package controllers

import (
	"strings"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/support"
)

type LocaleController struct {
}

func NewLocaleController() *LocaleController {
	return &LocaleController{}
}

// Switch persists the requested locale and redirects back (PRD §6).
func (r *LocaleController) Switch(ctx http.Context) http.Response {
	locale := ctx.Request().Route("locale")
	if !support.IsAllowedLocale(locale) {
		return ctx.Response().Redirect(http.StatusFound, "/")
	}

	support.SwitchLocale(ctx, locale)
	return ctx.Response().Redirect(http.StatusFound, backURL(ctx))
}

func backURL(ctx http.Context) string {
	referer := ctx.Request().Header("Referer")
	host := ctx.Request().Host()
	if referer != "" && (strings.HasPrefix(referer, "http://"+host) || strings.HasPrefix(referer, "https://"+host)) {
		return referer
	}

	return "/"
}
