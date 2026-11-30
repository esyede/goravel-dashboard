package feature

import (
	"context"
	"html"

	"github.com/goravel/framework/facades"
)

// Helpers for assertions on server-rendered (templ) pages.

// flashed is the toast marker a page renders for a flashed lang key (en).
func flashed(key string) string {
	return `data-message="` + html.EscapeString(facades.Lang(context.Background()).Get(key)) + `"`
}

// flashedIn is flashed for another locale.
func flashedIn(locale, key string) string {
	translator := facades.Lang(context.Background())
	translator.SetLocale(locale)
	defer translator.SetLocale("en")

	return `data-message="` + html.EscapeString(translator.Get(key)) + `"`
}

// alerted is how guest pages (login, onboarding…) show a flash inline (en).
func alerted(tone, key string) string {
	return `data-alert="` + tone + `">` + html.EscapeString(facades.Lang(context.Background()).Get(key)) + `<`
}

// listedEmail is how list pages print a user's email under their name.
func listedEmail(email string) string {
	return `<small class="text-muted">` + email + `</small>`
}

// fieldError is how a form renders a field's validation message (en).
func fieldError(field, key string) string {
	return `id="` + field + `-error">` + html.EscapeString(facades.Lang(context.Background()).Get(key)) + `<`
}
