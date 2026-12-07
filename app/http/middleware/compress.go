package middleware

import (
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/compress"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/support"
)

type compressResponses struct {
	handler fiber.Handler
}

// Compress encodes responses with brotli or gzip, whichever the client
// accepts: pages, htmx fragments, JSON and the /ui assets shrink to a
// fraction. Only compressible types over 200 bytes are encoded (fasthttp's
// rule), so images, archives and backups pass through untouched. Turn it
// off with HTTP_COMPRESS=false when a proxy in front already compresses.
//
// It runs Fiber's own middleware on the request's Fiber context, outermost,
// so it sees the finished response.
func Compress() http.Middleware {
	if !facades.Config().GetBool("http.compress", true) {
		return &compressResponses{}
	}

	return &compressResponses{handler: compress.New(compress.Config{Level: compress.LevelDefault})}
}

func (r *compressResponses) Signature() string {
	return "compress"
}

func (r *compressResponses) Handle(ctx http.Context) {
	native, ok := ctx.(interface{ Instance() fiber.Ctx })
	// The dev event stream must reach the browser as it is written.
	if r.handler == nil || !ok || ctx.Request().Path() == support.LiveReloadPath {
		ctx.Request().Next()
		return
	}
	if err := r.handler(native.Instance()); err != nil {
		panic(err)
	}
}
