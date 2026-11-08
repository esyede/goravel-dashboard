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

	if userID := session.Get("user_id"); userID != nil {
		facades.Orm().Query().Exec("UPDATE users SET locale = ? WHERE id = ?", locale, userID)
	}
	if adminID := session.Get("admin_id"); adminID != nil {
		facades.Orm().Query().Exec("UPDATE admins SET locale = ? WHERE id = ?", locale, adminID)
	}
}

func accountLocale(ctx http.Context) string {
	session := ctx.Request().Session()
	if session == nil {
		return ""
	}

	var row struct {
		Locale string
	}

	if userID := session.Get("user_id"); userID != nil {
		if err := facades.Orm().Query().Raw("SELECT locale FROM users WHERE id = ?", userID).Scan(&row); err == nil {
			return row.Locale
		}
	}
	if adminID := session.Get("admin_id"); adminID != nil {
		if err := facades.Orm().Query().Raw("SELECT locale FROM admins WHERE id = ?", adminID).Scan(&row); err == nil {
			return row.Locale
		}
	}

	return ""
}
