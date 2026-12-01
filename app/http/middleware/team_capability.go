package middleware

import (
	"slices"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

type teamCapability struct {
	key string
}

// TeamCapability answers 403 when the current team (TeamAccess runs first)
// is not entitled to a capability (D24): the route exists, this team just
// may not use it. A feature switched off globally is closed earlier by
// Feature (404). Unknown keys panic at boot (typo guard).
func TeamCapability(key string) http.Middleware {
	if !slices.Contains(services.TeamCapabilities, key) {
		panic("middleware.TeamCapability: unknown capability " + key)
	}

	return &teamCapability{key: key}
}

func (r *teamCapability) Signature() string {
	return "team_capability:" + r.key
}

func (r *teamCapability) Handle(ctx http.Context) {
	if services.TeamAllows(ctx, support.Team(ctx), r.key) {
		ctx.Request().Next()
		return
	}

	// Not calling Next ends the chain (same as TeamAccess).
	_ = views.RenderError(ctx, http.StatusForbidden).Render()
}
