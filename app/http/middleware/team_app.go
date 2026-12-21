package middleware

import (
	"github.com/goravel/framework/contracts/http"

	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

type teamApp struct {
	key string
}

// TeamApp answers 404 while the application does not work for the current
// team (TeamAccess runs first): withdrawn by the admin, left out of the
// team's plan or not switched on. Unknown keys panic at boot (typo guard).
func TeamApp(key string) http.Middleware {
	if _, ok := services.AppSpecOf(key); !ok {
		panic("middleware.TeamApp: unknown application " + key)
	}

	return &teamApp{key: key}
}

func (r *teamApp) Signature() string {
	return "team_app:" + r.key
}

func (r *teamApp) Handle(ctx http.Context) {
	if services.AppEnabled(ctx, support.Team(ctx), r.key) {
		ctx.Request().Next()
		return
	}

	_ = views.RenderError(ctx, http.StatusNotFound).Render()
}
