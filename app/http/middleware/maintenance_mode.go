package middleware

import (
	"strings"

	"github.com/goravel/framework/contracts/http"

	app "goravel/app/http"
	"goravel/app/services"
)

// maintenanceExemptPathPrefixes are never blocked (I13).
var maintenanceExemptPathPrefixes = []string{
	"/admin",
	"/api/v1",
	"/impersonation/exit",
	"/locale/",
	"/build",
	"/resources",
	"/@",
	"/node_modules/",
	"/src/",
	"/favicon",
	"/.well-known",
	"/.vite",
}

type maintenanceMode struct {
}

// MaintenanceMode answers 503 for member routes while app.maintenance is on (I13).
func MaintenanceMode() http.Middleware {
	return &maintenanceMode{}
}

func (r *maintenanceMode) Signature() string {
	return "maintenance_mode"
}

func (r *maintenanceMode) Handle(ctx http.Context) {
	if maintenanceAllowed(ctx.Request().Path()) || !services.NewSettingsService().Bool(ctx, "app.maintenance") {
		ctx.Request().Next()
		return
	}

	_ = app.NewInertiaError(ctx, http.StatusServiceUnavailable).Render()
}

func maintenanceAllowed(path string) bool {
	for _, prefix := range maintenanceExemptPathPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}

	return false
}
