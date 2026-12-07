package controllers

import (
	"net/url"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/services"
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

	// Locked to one language: nothing to switch, and the member's stored
	// choice stays for when the lock is lifted.
	if _, locked := services.LockedLocale(ctx); locked {
		return ctx.Response().Redirect(http.StatusFound, backURL(ctx))
	}

	support.SwitchLocale(ctx, locale)
	return ctx.Response().Redirect(http.StatusFound, backURL(ctx))
}

func backURL(ctx http.Context) string {
	// Only back to this host: a prefix check would let "app.test.evil.example" through.
	referer, err := url.Parse(ctx.Request().Header("Referer"))
	if err == nil && (referer.Scheme == "http" || referer.Scheme == "https") && referer.Host == ctx.Request().Host() {
		return referer.String()
	}

	return "/"
}
