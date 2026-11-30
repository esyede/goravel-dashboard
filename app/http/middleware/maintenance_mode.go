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
	"/ui/",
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
	if maintenanceAllowed(ctx.Request().Path()) || adminTwoFactorChallenge(ctx) || !services.NewSettingsService().Bool(ctx, "app.maintenance") {
		ctx.Request().Next()
		return
	}

	_ = app.NewInertiaError(ctx, http.StatusServiceUnavailable).Render()
}

func maintenanceAllowed(path string) bool {
	if path == "/up" {
		return true
	}

	for _, prefix := range maintenanceExemptPathPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}

	return false
}

// adminTwoFactorChallenge lets an admin finish the /login/2fa step during
// maintenance — otherwise 2FA admins could never reach the panel (I13).
func adminTwoFactorChallenge(ctx http.Context) bool {
	if ctx.Request().Path() != "/login/2fa" || ctx.Request().Session() == nil {
		return false
	}

	pending, _ := ctx.Request().Session().Get("pending_2fa").(string)

	return strings.HasPrefix(pending, "admin:")
}
