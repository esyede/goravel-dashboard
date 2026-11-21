package controllers

import (
	"fmt"
	origin "net/http"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	inertia "github.com/romsar/gonertia/v3"

	app "goravel/app/http"
	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

type ProjectController struct {
	projects *services.ProjectService
}

func NewProjectController() *ProjectController {
	return &ProjectController{
		projects: services.NewProjectService(),
	}
}

// Index lists the team's projects (§6; reads are open to all members).
func (r *ProjectController) Index(ctx http.Context) http.Response {
	team := support.Team(ctx)

	rows := []any{}
	for _, project := range r.projects.Projects(team) {
		rows = append(rows, projectRow(&project))
	}

	return app.NewInertiaResponse(ctx, "projects/index", inertia.Props{
		"projects": rows,
	})
}

// ShowCreate renders the new-project form (§6).
func (r *ProjectController) ShowCreate(ctx http.Context) http.Response {
	return app.NewInertiaResponse(ctx, "projects/create")
}

// Store creates a project (manage_projects, §5).
func (r *ProjectController) Store(ctx http.Context) http.Response {
	team := support.Team(ctx)
	projectsPath := fmt.Sprintf("/teams/%d/projects", team.ID)

	if response := r.validate(ctx, projectsPath+"/create"); response != nil {
		return response
	}

	project, err := r.projects.Create(
		support.User(ctx),
		team,
		strings.TrimSpace(ctx.Request().Input("name")),
		strings.TrimSpace(ctx.Request().Input("description")),
	)
	if err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, projectsPath+"/create")
	}

	if err := services.Log(ctx, "project.create", "project", &project.ID, &team.ID, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "project.created")
	return ctx.Response().Redirect(http.StatusFound, projectsPath)
}

// Show renders one project (§6).
func (r *ProjectController) Show(ctx http.Context) http.Response {
	team := support.Team(ctx)

	project, err := r.projects.Find(team, ctx.Request().Route("project"))
	if err != nil {
		return projectNotFound(ctx)
	}

	return app.NewInertiaResponse(ctx, "projects/show", inertia.Props{
		"project": projectRow(project),
	})
}

// ShowEdit renders the edit form (§6).
func (r *ProjectController) ShowEdit(ctx http.Context) http.Response {
	team := support.Team(ctx)

	project, err := r.projects.Find(team, ctx.Request().Route("project"))
	if err != nil {
		return projectNotFound(ctx)
	}

	return app.NewInertiaResponse(ctx, "projects/edit", inertia.Props{
		"project": projectRow(project),
	})
}

// Update edits a project (manage_projects, §5).
func (r *ProjectController) Update(ctx http.Context) http.Response {
	team := support.Team(ctx)
	projectsPath := fmt.Sprintf("/teams/%d/projects", team.ID)

	project, err := r.projects.Find(team, ctx.Request().Route("project"))
	if err != nil {
		return projectNotFound(ctx)
	}

	if response := r.validate(ctx, fmt.Sprintf("%s/%d/edit", projectsPath, project.ID)); response != nil {
		return response
	}

	if err := r.projects.Update(
		support.User(ctx),
		team,
		project,
		strings.TrimSpace(ctx.Request().Input("name")),
		strings.TrimSpace(ctx.Request().Input("description")),
	); err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, projectsPath)
	}

	if err := services.Log(ctx, "project.update", "project", &project.ID, &team.ID, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "project.updated")
	return ctx.Response().Redirect(http.StatusFound, projectsPath)
}

// Destroy deletes a project (manage_projects, §5).
func (r *ProjectController) Destroy(ctx http.Context) http.Response {
	team := support.Team(ctx)
	projectsPath := fmt.Sprintf("/teams/%d/projects", team.ID)

	project, err := r.projects.Find(team, ctx.Request().Route("project"))
	if err != nil {
		return projectNotFound(ctx)
	}

	if err := r.projects.Delete(support.User(ctx), team, project); err != nil {
		support.FlashServiceError(ctx, err)
		return ctx.Response().Redirect(http.StatusFound, projectsPath)
	}

	if err := services.Log(ctx, "project.delete", "project", &project.ID, &team.ID, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "project.deleted")
	return ctx.Response().Redirect(http.StatusFound, projectsPath)
}

// validate runs the M4-1 rules; a non-nil response means "stop and return it".
func (r *ProjectController) validate(ctx http.Context, backPath string) http.Response {
	validator, err := ctx.Request().Validate(map[string]any{
		"name":        "required|string|max:120",
		"description": "max:2000",
	})
	if err != nil {
		support.FlashError(ctx, "app.errors.server")
		return ctx.Response().Redirect(http.StatusFound, backPath)
	}

	if validator.Fails() {
		support.FlashErrors(ctx, support.FlattenErrors(validator.Errors().All()))
		return ctx.Response().Redirect(http.StatusFound, backPath)
	}

	return nil
}

// projectRow shapes a project for Inertia props.
func projectRow(project *models.Project) map[string]any {
	description := ""
	if project.Description != nil {
		description = *project.Description
	}

	row := map[string]any{
		"id":          project.ID,
		"name":        project.Name,
		"description": description,
		"updatedAt":   "",
		"createdAt":   "",
	}
	if project.UpdatedAt != nil {
		row["updatedAt"] = project.UpdatedAt.ToDateTimeString()
	}
	if project.CreatedAt != nil {
		row["createdAt"] = project.CreatedAt.ToDateTimeString()
	}

	return row
}

// projectNotFound answers cross-team or missing ids with a branded 404 (D6, M5-2).
func projectNotFound(ctx http.Context) http.Response {
	return app.NewInertiaError(ctx, origin.StatusNotFound)
}
