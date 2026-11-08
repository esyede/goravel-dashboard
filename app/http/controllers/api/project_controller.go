package api

import (
	"strings"

	"github.com/goravel/framework/contracts/http"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

type ProjectController struct {
	projects *services.ProjectService
}

func NewProjectController() *ProjectController {
	return &ProjectController{projects: services.NewProjectService()}
}

// Index lists the token team's projects (§6).
func (r *ProjectController) Index(ctx http.Context) http.Response {
	team, ok := tokenTeam(ctx)
	if !ok {
		return errorResponse(ctx, http.StatusNotFound, "not_found", nil)
	}

	all := r.projects.Projects(team)
	current := page(ctx)
	start, end := paginate(len(all), current, perPage)

	rows := make([]map[string]any, 0, end-start)
	for index := start; index < end; index++ {
		rows = append(rows, projectRow(&all[index]))
	}

	return ctx.Response().Json(http.StatusOK, list(rows, current, perPage, len(all)))
}

// Store creates a project — writes need manage_projects (§6, D13).
func (r *ProjectController) Store(ctx http.Context) http.Response {
	team, ok := tokenTeam(ctx)
	if !ok {
		return errorResponse(ctx, http.StatusNotFound, "not_found", nil)
	}

	name, description, response := r.validate(ctx)
	if response != nil {
		return response
	}

	project, err := r.projects.Create(actor(ctx), team, name, description)
	if err != nil {
		return mapError(ctx, err)
	}

	return ctx.Response().Json(http.StatusCreated, data(projectRow(project)))
}

// Show returns one project of the token team (§6); foreign ids are 404.
func (r *ProjectController) Show(ctx http.Context) http.Response {
	team, ok := tokenTeam(ctx)
	if !ok {
		return errorResponse(ctx, http.StatusNotFound, "not_found", nil)
	}

	project, err := r.projects.Find(team, ctx.Request().Route("project"))
	if err != nil {
		return mapError(ctx, err)
	}

	return ctx.Response().Json(http.StatusOK, data(projectRow(project)))
}

// Update edits a project — writes need manage_projects (§6, D13).
func (r *ProjectController) Update(ctx http.Context) http.Response {
	team, ok := tokenTeam(ctx)
	if !ok {
		return errorResponse(ctx, http.StatusNotFound, "not_found", nil)
	}

	project, err := r.projects.Find(team, ctx.Request().Route("project"))
	if err != nil {
		return mapError(ctx, err)
	}

	name, description, response := r.validate(ctx)
	if response != nil {
		return response
	}

	if err := r.projects.Update(actor(ctx), team, project, name, description); err != nil {
		return mapError(ctx, err)
	}

	return ctx.Response().Json(http.StatusOK, data(projectRow(project)))
}

// Destroy deletes a project — writes need manage_projects (§6, D13).
func (r *ProjectController) Destroy(ctx http.Context) http.Response {
	team, ok := tokenTeam(ctx)
	if !ok {
		return errorResponse(ctx, http.StatusNotFound, "not_found", nil)
	}

	project, err := r.projects.Find(team, ctx.Request().Route("project"))
	if err != nil {
		return mapError(ctx, err)
	}

	if err := r.projects.Delete(actor(ctx), team, project); err != nil {
		return mapError(ctx, err)
	}

	return ctx.Response().NoContent(http.StatusNoContent)
}

// validate runs the M4-1 project rules (mirrors the web controller); a
// non-nil response means "stop and return it".
func (r *ProjectController) validate(ctx http.Context) (string, string, http.Response) {
	validator, err := ctx.Request().Validate(map[string]any{
		"name":        "required|string|max:120",
		"description": "max:2000",
	})
	if err != nil {
		return "", "", errorResponse(ctx, http.StatusInternalServerError, "server_error", nil)
	}

	if validator.Fails() {
		return "", "", errorResponse(ctx, http.StatusUnprocessableEntity, "validation_failed", support.FlattenErrors(validator.Errors().All()))
	}

	return strings.TrimSpace(ctx.Request().Input("name")), ctx.Request().Input("description"), nil
}

// projectRow shapes one project for the §4.7 envelope.
func projectRow(project *models.Project) map[string]any {
	description := ""
	if project.Description != nil {
		description = *project.Description
	}

	return map[string]any{
		"id":          project.ID,
		"name":        project.Name,
		"description": description,
		"created_at":  project.CreatedAt,
		"updated_at":  project.UpdatedAt,
	}
}
