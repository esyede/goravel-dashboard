package routes

import (
	"github.com/goravel/framework/facades"
	frameworkmiddleware "github.com/goravel/framework/http/middleware"

	"goravel/app/http/controllers/api"
	"goravel/app/http/middleware"
)

// Api registers the public REST API (§6, §4.7, D13).
func Api() {
	meController := api.NewMeController()
	teamController := api.NewTeamController()
	projectController := api.NewProjectController()

	guarded := facades.Route().Middleware(frameworkmiddleware.Throttle("api"), middleware.AuthenticateToken())

	guarded.Get("/api/v1/me", meController.Me)

	guarded.Get("/api/v1/teams/{team}", teamController.Show)
	guarded.Get("/api/v1/teams/{team}/members", teamController.Members)

	guarded.Get("/api/v1/teams/{team}/projects", projectController.Index)
	guarded.Post("/api/v1/teams/{team}/projects", projectController.Store)
	guarded.Get("/api/v1/teams/{team}/projects/{project}", projectController.Show)
	guarded.Patch("/api/v1/teams/{team}/projects/{project}", projectController.Update)
	guarded.Delete("/api/v1/teams/{team}/projects/{project}", projectController.Destroy)
}
