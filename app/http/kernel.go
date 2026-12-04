package http

import (
	"strings"

	"github.com/goravel/framework/contracts/http"
	sessionmiddleware "github.com/goravel/framework/session/middleware"

	"goravel/app/http/middleware"
)

type Kernel struct {
}

// The application's global HTTP middleware stack.
// These middleware are run during every request to your application.
func (kernel Kernel) Middleware() []http.Middleware {
	return []http.Middleware{
		middleware.RequestID(),
		middleware.SecurityHeaders(),
		middleware.ValidInput(),
		&webSession{inner: sessionmiddleware.StartSession()},
	}
}

// webSession starts the cookie session everywhere except the stateless public
// API (§4.7), the health probes and UI assets: Bearer requests, probes and
// asset fetches must not mint a session file + Set-Cookie each call.
type webSession struct {
	inner http.Middleware
}

func (r *webSession) Signature() string {
	return "web_session"
}

func (r *webSession) Handle(ctx http.Context) {
	if path := ctx.Request().Path(); strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/ui/") || path == "/up" || path == "/ready" {
		ctx.Request().Next()
		return
	}

	r.inner.Handle(ctx)
}
