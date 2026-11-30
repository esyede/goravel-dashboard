package middleware

import (
	nethttp "net/http"
	"net/url"

	"github.com/gofiber/fiber/v3"
	"github.com/goravel/framework/contracts/http"

	"goravel/app/views"
)

type htmxRedirect struct {
}

// HtmxRedirect turns a redirect answer to an htmx request into an htmx
// navigation, so controllers keep their plain "flash + redirect" flow:
// a migrated target gets HX-Location (ajax swap, URL pushed), a page still on
// Svelte gets HX-Redirect (full load, its app must boot). Without this the
// XHR would silently follow the redirect and swap the target page into the
// current URL.
func HtmxRedirect() http.Middleware {
	return &htmxRedirect{}
}

func (r *htmxRedirect) Signature() string {
	return "htmx_redirect"
}

func (r *htmxRedirect) Handle(ctx http.Context) {
	ctx.Request().Next()

	if ctx.Request().Header("HX-Request") != "true" {
		return
	}

	fiberCtx, ok := ctx.(interface{ Instance() fiber.Ctx })
	if !ok {
		return
	}

	response := fiberCtx.Instance().Response()
	switch response.StatusCode() {
	case nethttp.StatusMovedPermanently, nethttp.StatusFound, nethttp.StatusSeeOther, nethttp.StatusTemporaryRedirect:
	default:
		return
	}

	location := string(response.Header.Peek("Location"))
	if location == "" {
		return
	}

	path := location
	if parsed, err := url.Parse(location); err == nil {
		path = parsed.Path
	}

	response.Header.Del("Location")
	response.SetStatusCode(nethttp.StatusOK)
	response.ResetBody()
	if views.IsMigrated(path) {
		response.Header.Set("HX-Location", location)
	} else {
		response.Header.Set("HX-Redirect", location)
	}
}
