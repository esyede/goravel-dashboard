package support

import (
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
)

var allowedLocales = []string{"en", "id"}

func IsAllowedLocale(locale string) bool {
	for _, allowed := range allowedLocales {
		if locale == allowed {
			return true
		}
	}

	return false
}

// ResolveLocale per PRD §4.5: account locale → session locale → defaultLocale → APP_LOCALE env.
func ResolveLocale(ctx http.Context, defaultLocale string) string {
	if locale := accountLocale(ctx); IsAllowedLocale(locale) {
		return locale
	}

	if session := ctx.Request().Session(); session != nil {
		if locale, ok := session.Get("locale").(string); ok && IsAllowedLocale(locale) {
			return locale
		}
	}

	if IsAllowedLocale(defaultLocale) {
		return defaultLocale
	}

	return facades.Config().GetString("app.locale")
}

// SwitchLocale persists the locale to the session and to the logged-in account (D5).
func SwitchLocale(ctx http.Context, locale string) {
	session := ctx.Request().Session()
	if session == nil {
		return
	}

	session.Put("locale", locale)

	if userID, ok := GuardID(ctx, UserGuard); ok {
		facades.Orm().Query().Table("users").Where("id = ?", userID).Update("locale", locale)
	}
	if adminID, ok := GuardID(ctx, AdminGuard); ok {
		facades.Orm().Query().Table("admins").Where("id = ?", adminID).Update("locale", locale)
	}
}

func accountLocale(ctx http.Context) string {
	if user := SessionUser(ctx); user != nil {
		return user.Locale
	}
	if admin := SessionAdmin(ctx); admin != nil {
		return admin.Locale
	}

	return ""
}
