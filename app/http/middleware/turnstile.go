package middleware

import (
	"github.com/goravel/framework/contracts/http"

	"goravel/app/services"
	"goravel/app/support"
)

type turnstile struct {
	back string
}

// Turnstile checks the Cloudflare Turnstile token of a form post (while the
// feature is on, services.VerifyTurnstile) and sends a failed one back to
// back with its message. It runs before the route's Throttle, so requests
// that fail the challenge never use up the rate-limit buckets of the email
// they name.
func Turnstile(back string) http.Middleware {
	return &turnstile{back: back}
}

func (r *turnstile) Signature() string {
	return "turnstile"
}

func (r *turnstile) Handle(ctx http.Context) {
	if err := services.VerifyTurnstile(ctx); err != nil {
		support.FlashServiceError(ctx, err)
		ctx.Response().Redirect(http.StatusFound, r.back).Render()
		return
	}

	ctx.Request().Next()
}
