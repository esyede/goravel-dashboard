package middleware

import (
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	app "goravel/app/http"
	"goravel/app/services"
	"goravel/app/support"
)

type feature struct {
	key string
}

// Feature closes a route while the admin has switched the feature off: the
// page answers 404 and the public API its §4.7 not_found envelope, exactly as
// if the route did not exist. Unknown keys panic at boot (typo guard).
func Feature(key string) http.Middleware {
	if !services.IsFeature(key) {
		panic("middleware.Feature: unknown feature " + key)
	}

	return &feature{key: key}
}

func (r *feature) Signature() string {
	return "feature:" + r.key
}

func (r *feature) Handle(ctx http.Context) {
	if services.FeatureEnabled(ctx, r.key) {
		ctx.Request().Next()
		return
	}

	if strings.HasPrefix(ctx.Request().Path(), "/api/") {
		ctx.Request().AbortWithStatusJson(http.StatusNotFound,
			support.APIErrorBody("not_found", facades.Lang(ctx).Get("api.errors.not_found"), nil))
		return
	}

	_ = app.NewInertiaError(ctx, http.StatusNotFound).Render()
}
