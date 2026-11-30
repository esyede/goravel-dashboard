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
	projectController := api.NewProjectController()

	// The api feature closes every endpoint before authentication runs.
	guarded := facades.Route().Middleware(frameworkmiddleware.Throttle("api"), middleware.Feature(services.FeatureAPI), middleware.AuthenticateToken())
	projects := facades.Route().Middleware(frameworkmiddleware.Throttle("api"), middleware.Feature(services.FeatureAPI), middleware.AuthenticateToken(), middleware.Feature(services.FeatureProjects))

	guarded.Get("/api/v1/me", meController.Me)

	guarded.Get("/api/v1/teams/{team}", teamController.Show)
	guarded.Get("/api/v1/teams/{team}/members", teamController.Members)

	projects.Get("/api/v1/teams/{team}/projects", projectController.Index)
	projects.Post("/api/v1/teams/{team}/projects", projectController.Store)
	projects.Get("/api/v1/teams/{team}/projects/{project}", projectController.Show)
	projects.Patch("/api/v1/teams/{team}/projects/{project}", projectController.Update)
	projects.Delete("/api/v1/teams/{team}/projects/{project}", projectController.Destroy)
}
