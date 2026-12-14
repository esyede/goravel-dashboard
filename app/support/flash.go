package support

import (
	"regexp"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
)

// langKey matches the dotted lang keys that service sentinel errors carry.
var langKey = regexp.MustCompile(`^[a-z][a-zA-Z0-9_]*(\.[a-zA-Z0-9_]+)+$`)

// IsLangKey reports whether a flashed message is a lang key (translated when
// shown) rather than text already translated with its placeholders filled.
func IsLangKey(message string) bool {
	return langKey.MatchString(message)
}

// FlashSuccess queues a success lang key for the next rendered page (PRD §4.4).
func FlashSuccess(ctx http.Context, key string) {
	if session := ctx.Request().Session(); session != nil {
		session.Put("flash.success", key)
	}
}

// FlashError queues an error lang key for the next rendered page (PRD §4.4).
func FlashError(ctx http.Context, key string) {
	if session := ctx.Request().Session(); session != nil {
		session.Put("flash.error", key)
	}
}

// FlashServiceError flashes a service error: sentinel errors are lang keys and
// pass through; anything else (wrapped DB errors…) is logged and shown as the
// generic server error so internals never reach the toast.
func FlashServiceError(ctx http.Context, err error) {
	if err == nil {
		return
	}
	if IsLangKey(err.Error()) {
		FlashError(ctx, err.Error())
		return
	}

	facades.Log().Error("request failed: " + err.Error())
	FlashError(ctx, "app.errors.server")
}

// FlashInviteLink queues the one-time raw invitation link (I5, M3-3).
func FlashInviteLink(ctx http.Context, link string) {
	if session := ctx.Request().Session(); session != nil {
		session.Put("flash.invite_link", link)
	}
}

// FlashRecoveryCodes queues the one-time raw recovery codes (I5, I16, M12-2).
func FlashRecoveryCodes(ctx http.Context, codes []string) {
	if session := ctx.Request().Session(); session != nil {
		session.Put("flash.recovery_codes", codes)
	}
}

// FlashTwoFactorSetup queues the pending QR + raw secret for the confirm step
// (I16, M12-2) — shown on the next two-factor page load.
func FlashTwoFactorSetup(ctx http.Context, qr, secret string) {
	if session := ctx.Request().Session(); session != nil {
		session.Put("flash.two_factor_setup", map[string]any{"qr": qr, "secret": secret})
	}
}

// FlashErrors queues per-field validation errors for the next rendered page (PRD §4.4).
func FlashErrors(ctx http.Context, errors map[string]string) {
	if session := ctx.Request().Session(); session != nil {
		values := make(map[string]any, len(errors))
		for field, message := range errors {
			values[field] = message
		}
		session.Put("errors", values)
	}
}

// FlattenErrors keeps the first validation message per field (§4.4).
func FlattenErrors(all map[string]map[string]string) map[string]string {
	errors := make(map[string]string, len(all))
	for field, messages := range all {
		for _, message := range messages {
			errors[field] = message
			break
		}
	}

	return errors
}

// FlashMcpToken queues the one-time raw MCP token, for the MCP page alone.
func FlashMcpToken(ctx http.Context, raw string) {
	if session := ctx.Request().Session(); session != nil {
		session.Put("flash.mcp_token", raw)
	}
}

// FlashApiToken queues the one-time raw API token (I15, M14-3).
func FlashApiToken(ctx http.Context, raw string) {
	if session := ctx.Request().Session(); session != nil {
		session.Put("flash.api_token", raw)
	}
}
