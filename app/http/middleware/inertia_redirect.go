package middleware

import (
	nethttp "net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/goravel/framework/contracts/http"
)

type inertiaRedirect struct {
}

// InertiaRedirect turns a 302 answer to an Inertia PUT/PATCH/DELETE into a
// 303, as the Inertia protocol requires (https://inertiajs.com/redirects).
// With a 302 the browser's XHR repeats the original method against the
// redirect target: PATCH /settings/profile loops onto itself and
// DELETE /teams/1/projects/2 becomes DELETE /teams/1/projects. gonertia ships
// this logic in its net/http middleware, which a fiber app never runs.
func InertiaRedirect() http.Middleware {
	return &inertiaRedirect{}
}

func (r *inertiaRedirect) Signature() string {
	return "inertia_redirect"
}

func (r *inertiaRedirect) Handle(ctx http.Context) {
	ctx.Request().Next()

	switch ctx.Request().Method() {
	case nethttp.MethodPut, nethttp.MethodPatch, nethttp.MethodDelete:
	default:
		return
	}
	if ctx.Request().Header("X-Inertia") == "" {
		return
	}

	fiberCtx, ok := ctx.(interface{ Instance() fiber.Ctx })
	if !ok {
		return
	}
	if response := fiberCtx.Instance().Response(); response.StatusCode() == nethttp.StatusFound {
		response.SetStatusCode(nethttp.StatusSeeOther)
	}
}
