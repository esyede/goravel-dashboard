package controllers

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// Session keys of the WebAuthn ceremony in progress (challenge + user handle).
const (
	passkeyRegisterKey = "passkey_register"
	passkeyLoginKey    = "passkey_login"
)

// PasskeyOptions starts adding a passkey to the signed-in account. It needs
// a current app code: a session alone must not be able to add a factor that
// would then pass the login challenge.
func PasskeyOptions(ctx http.Context, account services.TwoFactorAccount) http.Response {
	if !services.PasskeyEnabled(ctx) {
		return passkeyJSONError(ctx, http.StatusNotFound, "app.errors.not_found_title")
	}
	if err := services.NewTwoFactorService().Verify(account, ctx.Request().Input("code")); err != nil {
		return passkeyJSONError(ctx, http.StatusUnprocessableEntity, services.ErrTwoFactorInvalidCode.Error())
	}

	options, state, err := services.NewPasskeyService().BeginRegistration(account)
	if err != nil {
		return passkeyJSONError(ctx, http.StatusUnprocessableEntity, passkeyErrorKey(err))
	}
	ctx.Request().Session().Put(passkeyRegisterKey, state)

	return passkeyOptionsResponse(ctx, options)
}

// PasskeyStore finishes adding a passkey; the answer is where to go next
// (the page shows the flash).
func PasskeyStore(ctx http.Context, account services.TwoFactorAccount, actorType string, actorID uint, page string) http.Response {
	if !services.PasskeyEnabled(ctx) {
		return passkeyJSONError(ctx, http.StatusNotFound, "app.errors.not_found_title")
	}
	session := ctx.Request().Session()
	state, _ := session.Get(passkeyRegisterKey).(string)
	session.Forget(passkeyRegisterKey)

	passkey, err := services.NewPasskeyService().FinishRegistration(account, state, []byte(ctx.Request().Input("credential")), ctx.Request().Input("name"))
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Json(http.StatusOK, http.Json{"redirect": page})
	}

	if err := services.Log(ctx, "2fa.passkey_added", actorType, &actorID, nil, map[string]any{"passkey": passkey.Name}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
	support.FlashSuccess(ctx, "settings.two_factor.passkey_added")

	return ctx.Response().Json(http.StatusOK, http.Json{"redirect": page})
}

// PasskeyDestroy removes one passkey; the app code stays the second factor.
// It takes a current code too: a stolen session alone must not strip the
// owner's factors.
func PasskeyDestroy(ctx http.Context, account services.TwoFactorAccount, actorType string, actorID uint, page string) http.Response {
	if err := services.NewTwoFactorService().VerifyAny(account, ctx.Request().Input("code")); err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, page)
	}
	passkey, err := services.NewPasskeyService().Delete(account, uint(ctx.Request().RouteInt("id")))
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, page)
	}

	if err := services.Log(ctx, "2fa.passkey_removed", actorType, &actorID, nil, map[string]any{"passkey": passkey.Name}); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}
	support.FlashSuccess(ctx, "settings.two_factor.passkey_removed")

	return ctx.Response().Redirect(http.StatusFound, page)
}

// PasskeyPanel is what the 2FA page shows about passkeys.
func PasskeyPanel(ctx http.Context, account services.TwoFactorAccount, base string) views.PasskeyPanel {
	panel := views.PasskeyPanel{Base: base, Enabled: services.PasskeyEnabled(ctx)}
	zone := support.Zone(ctx)
	for _, row := range services.NewPasskeyService().List(account) {
		panel.Items = append(panel.Items, views.PasskeyItem{ID: row.ID, Name: row.Name, CreatedAt: passkeyTime(zone, row.CreatedAt), LastUsedAt: passkeyTime(zone, row.LastUsedAt)})
	}

	return panel
}

func passkeyTime(zone *time.Location, at *carbon.DateTime) support.Stamp {
	return support.StampTime(zone, at, "Y-m-d H:i")
}

func passkeyOptionsResponse(ctx http.Context, options []byte) http.Response {
	body, err := json.Marshal(map[string]json.RawMessage{"options": options})
	if err != nil {
		return passkeyJSONError(ctx, http.StatusInternalServerError, "app.errors.server")
	}
	ctx.Response().Header("Cache-Control", "no-store")

	return ctx.Response().Data(http.StatusOK, "application/json", body)
}

func passkeyJSONError(ctx http.Context, status int, key string) http.Response {
	p := views.NewPage(ctx)
	if support.Admin(ctx) != nil {
		p = views.NewAdminPage(ctx)
	}

	return ctx.Response().Json(status, http.Json{"error": p.T(key)})
}

// passkeyErrorKey keeps internals out of the answer: sentinel errors are
// lang keys, anything else is logged.
func passkeyErrorKey(err error) string {
	for _, known := range []error{services.ErrPasskeyNone, services.ErrPasskeyFailed, services.ErrPasskeyLimit, services.ErrTwoFactorNotEnabled} {
		if err == known {
			return known.Error()
		}
	}
	facades.Log().Error("passkey: " + err.Error())

	return "app.errors.server"
}
