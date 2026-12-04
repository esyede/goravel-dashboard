package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/support"
)

type requestID struct {
	accessLog bool
}

// RequestID gives every request an id: the X-Request-Id a proxy sent (when
// it looks like one) or a new random one. It is echoed in the response
// header and used in the error log, so a user's report or a proxy log line
// leads to the matching entry. With LOG_REQUESTS=true each request is also
// logged (method, path, status, duration, client IP, id).
func RequestID() http.Middleware {
	return &requestID{accessLog: facades.Config().GetBool("logging.requests")}
}

func (r *requestID) Signature() string {
	return "request_id"
}

func (r *requestID) Handle(ctx http.Context) {
	id := ctx.Request().Header(support.RequestIDHeader)
	if !support.ValidRequestID(id) {
		id = newRequestID()
	}
	ctx.WithValue(support.RequestIDKey, id)
	ctx.Response().Header(support.RequestIDHeader, id)

	started := time.Now()
	ctx.Request().Next()

	if r.accessLog {
		facades.Log().Info(fmt.Sprintf("request %s %s %d %dms ip=%s id=%s",
			ctx.Request().Method(), ctx.Request().Path(), ctx.Response().Origin().Status(),
			time.Since(started).Milliseconds(), support.ClientIP(ctx), id))
	}
}

func newRequestID() string {
	var raw [12]byte
	_, _ = rand.Read(raw[:])

	return hex.EncodeToString(raw[:])
}
