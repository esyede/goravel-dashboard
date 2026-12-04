package services

import (
	"encoding/json"
	"errors"
	"fmt"
	nethttp "net/http"
	"net/url"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/support"
)

// Cloudflare Turnstile (feature "turnstile") guards the member login form:
// the widget puts a token in the form field cf-turnstile-response and the
// server checks it once with siteverify before a magic link is mailed.
// https://developers.cloudflare.com/turnstile/get-started/server-side-validation/

// TurnstileVerifyURL is Cloudflare's siteverify endpoint (tests point it
// at a fake server).
var TurnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// TurnstileField is the form field the widget fills in.
const TurnstileField = "cf-turnstile-response"

var (
	ErrTurnstileFailed      = errors.New("auth.turnstile.failed")
	ErrTurnstileUnavailable = errors.New("auth.turnstile.unavailable")
)

// Below http.request_timeout (10s), like the payment gateways.
var turnstileClient = &nethttp.Client{Timeout: 5 * time.Second}

// TurnstileSiteKey is the key the login form renders the widget with; ""
// while the feature is off or a key is missing (no challenge then).
func TurnstileSiteKey(ctx http.Context) string {
	if !FeatureEnabled(ctx, FeatureTurnstile) {
		return ""
	}
	settings := NewSettingsService()
	siteKey := settings.String(ctx, "turnstile.site_key")
	if siteKey == "" || settings.String(ctx, "turnstile.secret_key") == "" {
		return ""
	}

	return siteKey
}

// VerifyTurnstile checks the request's widget token. Nothing to check while
// Turnstile is not active; a missing or rejected token is
// ErrTurnstileFailed, Cloudflare not answering ErrTurnstileUnavailable.
func VerifyTurnstile(ctx http.Context) error {
	if TurnstileSiteKey(ctx) == "" {
		return nil
	}
	token := ctx.Request().Input(TurnstileField)
	// Cloudflare tokens are at most 2048 characters.
	if token == "" || len(token) > 2048 {
		return ErrTurnstileFailed
	}

	form := url.Values{
		"secret":   {NewSettingsService().String(ctx, "turnstile.secret_key")},
		"response": {token},
	}
	if ip := support.ClientIP(ctx); ip != "" {
		form.Set("remoteip", ip)
	}
	response, err := turnstileClient.Post(TurnstileVerifyURL, "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	if err != nil {
		facades.Log().Warning(fmt.Sprintf("turnstile siteverify: %v", err))
		return ErrTurnstileUnavailable
	}
	defer response.Body.Close()

	var result struct {
		Success    bool     `json:"success"`
		ErrorCodes []string `json:"error-codes"`
	}
	if response.StatusCode != nethttp.StatusOK || json.NewDecoder(response.Body).Decode(&result) != nil {
		facades.Log().Warning(fmt.Sprintf("turnstile siteverify: status %d", response.StatusCode))
		return ErrTurnstileUnavailable
	}
	if !result.Success {
		for _, code := range result.ErrorCodes {
			// Our keys are wrong, not the visitor: worth an admin's look.
			if strings.HasPrefix(code, "invalid-input-secret") || code == "missing-input-secret" {
				facades.Log().Error("turnstile: the secret key is invalid; check Settings › Features › Turnstile")
				return ErrTurnstileUnavailable
			}
		}
		return ErrTurnstileFailed
	}

	return nil
}
