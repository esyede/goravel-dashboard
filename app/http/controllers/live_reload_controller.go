package controllers

import (
	"bufio"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/goravel/framework/contracts/http"

	"goravel/app/support"
)

// liveReloadPing keeps the event stream from looking idle to proxies.
const liveReloadPing = 15 * time.Second

// LiveReload is the dev-only event stream behind /ui/dev-reload.js (air,
// support.LiveReload): it sends this process's BootID and stays open. When
// air restarts the server the connection drops, the browser reconnects
// (retry: 500 ms) and gets the new BootID, and the page reloads. One open
// connection per visible tab replaces polling /up every second, which
// logged a request line a second per tab in the air terminal. Off, it is
// a plain 404.
//
// The stream is set on fasthttp directly: Goravel's Response().Stream
// returns an error variable its stream goroutine writes (a data race in
// goravel/fiber v1.18.1). The writer below touches no request context,
// which Goravel releases as soon as this handler returns.
func LiveReload(ctx http.Context) http.Response {
	native, ok := ctx.(interface{ Instance() fiber.Ctx })
	if !support.LiveReload() || !ok {
		return ctx.Response().String(http.StatusNotFound, "")
	}

	fctx := native.Instance()
	fctx.Set("Content-Type", "text/event-stream")
	fctx.Set("Cache-Control", "no-store")
	fctx.Set("X-Accel-Buffering", "no")
	fctx.Status(http.StatusOK)

	boot, streamFor := support.BootID, support.LiveReloadStreamFor
	fctx.RequestCtx().SetBodyStreamWriter(func(w *bufio.Writer) {
		if _, err := w.WriteString("retry: 500\ndata: " + boot + "\n\n"); err != nil {
			return
		}
		if err := w.Flush(); err != nil {
			return
		}

		// Ends on its own (the browser reconnects), when the client leaves
		// (a write fails) or when shutdown begins, so it never holds up a
		// graceful stop.
		deadline := time.Now().Add(streamFor)
		lastPing := time.Now()
		for time.Now().Before(deadline) && !support.Draining() {
			time.Sleep(250 * time.Millisecond)
			if time.Since(lastPing) < liveReloadPing {
				continue
			}
			lastPing = time.Now()
			if _, err := w.WriteString(": ping\n\n"); err != nil {
				return
			}
			if err := w.Flush(); err != nil {
				return
			}
		}
	})

	return nil
}
