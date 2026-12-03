package support

import (
	"bufio"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"github.com/gofiber/fiber/v3"
)

// Stream answers a body written by step after the handler returns (a large
// download). Use it instead of ctx.Response().Stream: goravel/fiber v1.18.1
// shares the writer's error with the fasthttp goroutine that runs it, a data
// race (goravel/goravel#1039). Here the error is logged inside that
// goroutine. step runs after the request context went back to the pool, so
// it must not use ctx. name labels the error in the log.
func Stream(ctx http.Context, status int, name string, step func(w http.StreamWriter) error) http.Response {
	return &streamResponse{ctx: ctx, status: status, name: name, step: step}
}

type streamResponse struct {
	ctx    http.Context
	status int
	name   string
	step   func(w http.StreamWriter) error
}

func (r *streamResponse) Render() error {
	instance, ok := r.ctx.(interface{ Instance() fiber.Ctx })
	if !ok {
		return r.ctx.Response().Stream(r.status, r.step).Render()
	}
	fctx := instance.Instance()
	if fctx.RequestCtx() == nil {
		return nil // the request timed out
	}

	fctx.Status(r.status)
	step, name := r.step, r.name
	fctx.RequestCtx().SetBodyStreamWriter(func(w *bufio.Writer) {
		if err := step(w); err != nil {
			facades.Log().Errorf("stream %s: %v", name, err)
		}
	})

	return nil
}
