package middleware

import (
	"strings"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/support"
)

type needsOnboarding struct {
}

// NeedsOnboarding blocks every page until the one-time onboarding is completed
// (§4.3, D2) — name and terms consent (I17, M13-1).
func NeedsOnboarding() http.Middleware {
	return &needsOnboarding{}
}

func (r *needsOnboarding) Signature() string {
	return "needs_onboarding"
}

func (r *needsOnboarding) Handle(ctx http.Context) {
	user := support.User(ctx)
	if user != nil && (user.Name == "" || user.TermsAcceptedAt == nil) && !allowedWithoutOnboarding(ctx.Request().Path()) {
		ctx.Response().Redirect(http.StatusFound, "/onboarding").Render()
		return
	}

	ctx.Request().Next()
}

func allowedWithoutOnboarding(path string) bool {
	allowed := []string{"/onboarding", "/logout", "/terms", "/privacy"}
	for _, prefix := range allowed {
		if path == prefix {
			return true
		}
	}

	return strings.HasPrefix(path, "/locale/")
}
