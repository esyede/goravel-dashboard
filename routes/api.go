package routes

import (
	"github.com/goravel/framework/facades"
	frameworkmiddleware "github.com/goravel/framework/http/middleware"

	"goravel/app/http/controllers/api"
	"goravel/app/http/middleware"
	"goravel/app/services"
)

// Api registers the public REST API (§6, §4.7, D13).
func Api() {
	meController := api.NewMeController()
	teamController := api.NewTeamController()

	// The api feature closes every endpoint before authentication runs.
	guarded := facades.Route().Middleware(frameworkmiddleware.Throttle("api"), middleware.Feature(services.FeatureAPI), middleware.AuthenticateToken())

	guarded.Get("/api/v1/me", meController.Me)

	guarded.Get("/api/v1/teams/{team}", teamController.Show)
	guarded.Get("/api/v1/teams/{team}/members", teamController.Members)

	// Read-only panel data for an admin's AI client.
	mcpController := api.NewMcpController()
	mcp := facades.Route().Middleware(frameworkmiddleware.Throttle("mcp"), middleware.Feature(services.FeatureMCP), middleware.AuthenticateMcp())
	mcp.Post("/api/mcp", mcpController.Store)
	mcp.Get("/api/mcp", mcpController.Show)
}
