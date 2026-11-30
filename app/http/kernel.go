package http

import (
	"bytes"
	"fmt"
	"maps"
	origin "net/http"
	"strings"

	"github.com/goravel/framework/contracts/http"
	sessionmiddleware "github.com/goravel/framework/session/middleware"
	inertia "github.com/romsar/gonertia/v3"

	"goravel/app/services"
	"goravel/app/views"
	"goravel/app/support"
)

type Kernel struct {
}

// The application's global HTTP middleware stack.
// These middleware are run during every request to your application.
func (kernel Kernel) Middleware() []http.Middleware {
	return []http.Middleware{
		&webSession{inner: sessionmiddleware.StartSession()},
	}
}

// webSession starts the cookie session everywhere except the stateless public
// API (§4.7), the health probe and built assets: Bearer requests, probes and
// asset fetches must not mint a session file + Set-Cookie each call.
type webSession struct {
	inner http.Middleware
}

func (r *webSession) Signature() string {
	return "web_session"
}

func (r *webSession) Handle(ctx http.Context) {
	if path := ctx.Request().Path(); strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/build/") || strings.HasPrefix(path, "/ui/") || path == "/up" {
		ctx.Request().Next()
		return
	}

	r.inner.Handle(ctx)
}

type InertiaResponse struct {
	ctx    http.Context
	path   string
	props  []inertia.Props
	status int
}

func NewInertiaResponse(ctx http.Context, path string, props ...inertia.Props) *InertiaResponse {
	return &InertiaResponse{
		ctx:   ctx,
		path:  path,
		props: props,
	}
}

// NewInertiaError renders errors/{status} with the matching HTTP status (M5-2).
func NewInertiaError(ctx http.Context, status int) *InertiaResponse {
	return &InertiaResponse{
		ctx:    ctx,
		path:   fmt.Sprintf("errors/%d", status),
		status: status,
	}
}

func (receiver *InertiaResponse) Render() error {
	i := receiver.ctx.Context().Value("inertia").(*inertia.Inertia)

	// Origin() carries the original headers so gonertia can detect X-Inertia requests.
	req := receiver.ctx.Request().Origin()
	req.RequestURI = receiver.ctx.Request().Url()

	settings := services.NewSettingsService()
	props := support.SharedProps(
		receiver.ctx,
		settings.String(receiver.ctx, "app.name"),
		settings.String(receiver.ctx, "app.default_locale"),
		services.TwoFactorEnabled(receiver.ctx),
	)
	// Feature switches (admin → Features) drive which menus and actions show.
	features := map[string]any{"twoFactor": services.TwoFactorEnabled(receiver.ctx)}
	for key, enabled := range services.FeatureStates(receiver.ctx) {
		features[key] = enabled
	}
	props["features"] = features
	// Pages already served by app/views: Svelte links there load the full page.
	props["migratedPaths"] = views.MigratedPrefixes
	if !features[services.FeatureNotifications].(bool) {
		props["notifications"] = map[string]any{"unread": 0, "latest": []any{}}
	}

	for _, p := range receiver.props {
		maps.Copy(props, p)
	}

	writer := &inertiaWriter{forced: receiver.status}
	if writer.forced == 0 {
		writer.status = origin.StatusOK
	} else {
		writer.status = writer.forced
	}

	if err := i.Render(writer, req, receiver.path, inertia.Props(props)); err != nil {
		return err
	}

	contentType := writer.header.Get("Content-Type")
	for key, values := range writer.header {
		if key == "Content-Type" || key == "Content-Length" {
			continue
		}
		for _, value := range values {
			receiver.ctx.Response().Header(key, value)
		}
	}

	return receiver.ctx.Response().Status(writer.status).Data(contentType, writer.buf.Bytes()).Render()
}

// inertiaWriter captures gonertia's net/http response so the status survives (M5-2).
type inertiaWriter struct {
	buf    bytes.Buffer
	header origin.Header
	status int
	forced int
}

func (w *inertiaWriter) Header() origin.Header {
	if w.header == nil {
		w.header = origin.Header{}
	}

	return w.header
}

func (w *inertiaWriter) Write(b []byte) (int, error) {
	return w.buf.Write(b)
}

func (w *inertiaWriter) WriteHeader(code int) {
	if w.forced != 0 {
		code = w.forced
	}

	w.status = code
}
