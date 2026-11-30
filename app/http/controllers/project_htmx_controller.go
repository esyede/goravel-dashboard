package controllers

import (
	"fmt"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// ProjectHtmxController is the Go-only UI prototype of the Projects module
// (templ + htmx + Alpine). Same services, permissions and flash keys as
// ProjectController; only the rendering differs.
type ProjectHtmxController struct {
	projects *services.ProjectService
}

func NewProjectHtmxController() *ProjectHtmxController {
	return &ProjectHtmxController{
		projects: services.NewProjectService(),
	}
}

func (r *ProjectHtmxController) Index(ctx http.Context) http.Response {
	p := r.page(ctx, "project.title")

	rows := []views.ProjectRow{}
	for _, project := range r.projects.Projects(support.Team(ctx)) {
		rows = append(rows, htmxProjectRow(&project))
	}

	return views.Render(ctx, http.StatusOK, views.ProjectsIndex(p, rows))
}

func (r *ProjectHtmxController) Show(ctx http.Context) http.Response {
	project, err := r.projects.Find(support.Team(ctx), ctx.Request().Route("project"))
	if err != nil {
		return r.notFound(ctx)
	}

	p := r.page(ctx, "")
	p.Title = project.Name
	p.Crumbs = append(p.Crumbs, views.Crumb{Label: project.Name})

	return views.Render(ctx, http.StatusOK, views.ProjectShow(p, htmxProjectRow(project)))
}

func (r *ProjectHtmxController) ShowCreate(ctx http.Context) http.Response {
	p := r.page(ctx, "project.create.title")

	return views.Render(ctx, http.StatusOK, views.ProjectCreate(p, views.ProjectForm{}))
}

func (r *ProjectHtmxController) Store(ctx http.Context) http.Response {
	team := support.Team(ctx)
	p := r.page(ctx, "project.create.title")

	form, ok := r.validate(ctx)
	if !ok {
		return r.invalid(ctx, views.ProjectCreate(p, form),
			views.ProjectFormFragment(p, p.TeamURL("/projects/create"), false, p.T("project.create.submit"), p.TeamURL("/projects"), form))
	}

	project, err := r.projects.Create(support.User(ctx), team, form.Name, form.Description)
	if err != nil {
		support.FlashServiceError(ctx, err)
		return views.Redirect(ctx, p.TeamURL("/projects"))
	}

	if err := services.Log(ctx, "project.create", "project", &project.ID, &team.ID, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "project.created")
	return views.Redirect(ctx, p.TeamURL("/projects"))
}

func (r *ProjectHtmxController) ShowEdit(ctx http.Context) http.Response {
	project, err := r.projects.Find(support.Team(ctx), ctx.Request().Route("project"))
	if err != nil {
		return r.notFound(ctx)
	}

	row := htmxProjectRow(project)
	p := r.editPage(ctx, row)

	return views.Render(ctx, http.StatusOK, views.ProjectEdit(p, row, views.ProjectForm{Name: row.Name, Description: row.Description}))
}

func (r *ProjectHtmxController) Update(ctx http.Context) http.Response {
	team := support.Team(ctx)

	project, err := r.projects.Find(team, ctx.Request().Route("project"))
	if err != nil {
		return r.notFound(ctx)
	}

	row := htmxProjectRow(project)
	p := r.editPage(ctx, row)
	projectURL := p.TeamURL(fmt.Sprintf("/projects/%d", project.ID))

	form, ok := r.validate(ctx)
	if !ok {
		return r.invalid(ctx, views.ProjectEdit(p, row, form),
			views.ProjectFormFragment(p, projectURL, true, p.T("project.edit.submit"), projectURL, form))
	}

	if err := r.projects.Update(support.User(ctx), team, project, form.Name, form.Description); err != nil {
		support.FlashServiceError(ctx, err)
		return views.Redirect(ctx, p.TeamURL("/projects"))
	}

	if err := services.Log(ctx, "project.update", "project", &project.ID, &team.ID, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "project.updated")
	return views.Redirect(ctx, projectURL)
}

func (r *ProjectHtmxController) Destroy(ctx http.Context) http.Response {
	team := support.Team(ctx)
	projectsURL := fmt.Sprintf("%s/teams/%d/projects", views.Base, team.ID)

	project, err := r.projects.Find(team, ctx.Request().Route("project"))
	if err != nil {
		return r.notFound(ctx)
	}

	if err := r.projects.Delete(support.User(ctx), team, project); err != nil {
		support.FlashServiceError(ctx, err)
		return views.Redirect(ctx, projectsURL)
	}

	if err := services.Log(ctx, "project.delete", "project", &project.ID, &team.ID, nil); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	support.FlashSuccess(ctx, "project.deleted")
	return views.Redirect(ctx, projectsURL)
}

// validate applies the M4-1 rules and returns the submitted values with any
// per-field errors.
func (r *ProjectHtmxController) validate(ctx http.Context) (views.ProjectForm, bool) {
	form := views.ProjectForm{
		Name:        strings.TrimSpace(ctx.Request().Input("name")),
		Description: strings.TrimSpace(ctx.Request().Input("description")),
		Errors:      map[string]string{},
	}

	validator, err := ctx.Request().Validate(map[string]any{
		"name":        "required|string|max:120",
		"description": "max:2000",
	})
	if err != nil {
		form.Errors["name"] = facades.Lang(ctx).Get("app.errors.server")
		return form, false
	}
	if validator.Fails() {
		form.Errors = support.FlattenErrors(validator.Errors().All())
		return form, false
	}

	return form, true
}

// invalid answers 422: htmx swaps only the form, a plain request gets the page.
func (r *ProjectHtmxController) invalid(ctx http.Context, page, fragment views.Component) http.Response {
	if views.IsHtmx(ctx) {
		return views.Render(ctx, http.StatusUnprocessableEntity, fragment)
	}

	return views.Render(ctx, http.StatusUnprocessableEntity, page)
}

func (r *ProjectHtmxController) page(ctx http.Context, titleKey string) *views.Page {
	p := views.NewPage(ctx)
	p.Crumbs = []views.Crumb{
		{Label: p.Team.Name, Href: p.SvelteURL("/dashboard")},
		{Label: p.T("project.title"), Href: p.TeamURL("/projects")},
	}
	if titleKey != "" {
		p.Title = p.T(titleKey)
		if titleKey != "project.title" {
			p.Crumbs = append(p.Crumbs, views.Crumb{Label: p.Title})
		}
	}

	return p
}

func (r *ProjectHtmxController) editPage(ctx http.Context, row views.ProjectRow) *views.Page {
	p := r.page(ctx, "")
	p.Title = p.T("project.edit.title")
	p.Crumbs = append(p.Crumbs,
		views.Crumb{Label: row.Name, Href: p.TeamURL(fmt.Sprintf("/projects/%d", row.ID))},
		views.Crumb{Label: p.Title},
	)

	return p
}

// notFound answers cross-team or missing ids with 404 (D6).
func (r *ProjectHtmxController) notFound(ctx http.Context) http.Response {
	return views.Render(ctx, http.StatusNotFound, views.NotFound(r.page(ctx, "")))
}

func htmxProjectRow(project *models.Project) views.ProjectRow {
	row := views.ProjectRow{ID: project.ID, Name: project.Name}
	if project.Description != nil {
		row.Description = *project.Description
	}
	if project.UpdatedAt != nil {
		row.UpdatedAt = project.UpdatedAt.ToDateTimeString()
	}
	if project.CreatedAt != nil {
		row.CreatedAt = project.CreatedAt.ToDateTimeString()
	}

	return row
}
