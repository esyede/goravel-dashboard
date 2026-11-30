package controllers

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// ProjectController is the team-scoped example module (M4): server-rendered
// templ pages, htmx forms (422 fragments, HX-Location after writes).
type ProjectController struct {
	projects *services.ProjectService
}

func NewProjectController() *ProjectController {
	return &ProjectController{
		projects: services.NewProjectService(),
	}
}

func (r *ProjectController) Index(ctx http.Context) http.Response {
	p := r.page(ctx, "project.title")
	team := support.Team(ctx)

	filters := views.ProjectFilters{
		Query:     strings.TrimSpace(ctx.Request().Query("q")),
		Days:      support.DayRangeFrom(ctx),
		DateField: ctx.Request().Query("date"),
		Sort:      ctx.Request().Query("sort"),
	}
	if filters.DateField != "updated" {
		filters.DateField = "created"
	}
	order := map[string][2]string{
		"updated": {"updated_at", "desc"}, "created": {"created_at", "desc"},
		"oldest": {"created_at", "asc"}, "name": {"name", "asc"},
	}
	if _, ok := order[filters.Sort]; !ok {
		filters.Sort = "updated"
	}

	scope := func() orm.Query {
		query := facades.Orm().Query().Model(&models.Project{}).Where("team_id", team.ID)
		if filters.Query != "" {
			like := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(filters.Query) + "%"
			query = query.Where("(LOWER(name) LIKE LOWER(?) ESCAPE '!' OR LOWER(COALESCE(description, '')) LIKE LOWER(?) ESCAPE '!')", like, like)
		}
		clauses, args := filters.Days.Clauses(filters.DateField + "_at")
		for i, clause := range clauses {
			query = query.Where(clause, args[i])
		}

		return query
	}

	const perPage = 25
	total, err := scope().Count()
	if err != nil {
		total = 0
	}
	lastPage := max(1, int((total+perPage-1)/perPage))
	page, _ := strconv.Atoi(ctx.Request().Query("page"))
	page = min(max(page, 1), lastPage)

	var projects []models.Project
	sort := order[filters.Sort]
	_ = scope().OrderBy(sort[0], sort[1]).OrderBy("id", sort[1]).Offset((page - 1) * perPage).Limit(perPage).Get(&projects)

	rows := []views.ProjectRow{}
	for _, project := range projects {
		rows = append(rows, projectRow(&project))
	}

	all, limit, full := r.projects.Usage(team)
	p.ProjectsFull = full
	pager := views.Pager{Page: page, LastPage: lastPage, Total: total, Base: p.TeamURL("/projects"), Query: filters.Values()}

	return views.Render(ctx, http.StatusOK, views.ProjectsIndex(p, rows, filters, pager, all, limit))
}

func (r *ProjectController) Show(ctx http.Context) http.Response {
	project, err := r.projects.Find(support.Team(ctx), ctx.Request().Route("project"))
	if err != nil {
		return r.notFound(ctx)
	}

	p := r.page(ctx, "")
	p.Title = project.Name
	p.Crumbs = append(p.Crumbs, views.Crumb{Label: project.Name})

	return views.Render(ctx, http.StatusOK, views.ProjectShow(p, projectRow(project)))
}

func (r *ProjectController) ShowCreate(ctx http.Context) http.Response {
	p := r.page(ctx, "project.create.title")
	if _, _, full := r.projects.Usage(support.Team(ctx)); full {
		support.FlashError(ctx, "project.limit_reached")
		return views.Redirect(ctx, p.TeamURL("/projects"))
	}

	return views.Render(ctx, http.StatusOK, views.ProjectCreate(p, views.ProjectForm{}))
}

func (r *ProjectController) Store(ctx http.Context) http.Response {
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

func (r *ProjectController) ShowEdit(ctx http.Context) http.Response {
	project, err := r.projects.Find(support.Team(ctx), ctx.Request().Route("project"))
	if err != nil {
		return r.notFound(ctx)
	}

	row := projectRow(project)
	p := r.editPage(ctx, row)

	return views.Render(ctx, http.StatusOK, views.ProjectEdit(p, row, views.ProjectForm{Name: row.Name, Description: row.Description}))
}

func (r *ProjectController) Update(ctx http.Context) http.Response {
	team := support.Team(ctx)

	project, err := r.projects.Find(team, ctx.Request().Route("project"))
	if err != nil {
		return r.notFound(ctx)
	}

	row := projectRow(project)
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

func (r *ProjectController) Destroy(ctx http.Context) http.Response {
	team := support.Team(ctx)
	projectsURL := fmt.Sprintf("/teams/%d/projects", team.ID)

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
func (r *ProjectController) validate(ctx http.Context) (views.ProjectForm, bool) {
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
func (r *ProjectController) invalid(ctx http.Context, page, fragment views.Component) http.Response {
	if views.IsHtmx(ctx) {
		return views.Render(ctx, http.StatusUnprocessableEntity, fragment)
	}

	return views.Render(ctx, http.StatusUnprocessableEntity, page)
}

func (r *ProjectController) page(ctx http.Context, titleKey string) *views.Page {
	p := views.NewPage(ctx)
	p.Crumbs = []views.Crumb{
		{Label: p.Team.Name, Href: p.TeamURL("/dashboard")},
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

func (r *ProjectController) editPage(ctx http.Context, row views.ProjectRow) *views.Page {
	p := r.page(ctx, "")
	p.Title = p.T("project.edit.title")
	p.Crumbs = append(p.Crumbs,
		views.Crumb{Label: row.Name, Href: p.TeamURL(fmt.Sprintf("/projects/%d", row.ID))},
		views.Crumb{Label: p.Title},
	)

	return p
}

// notFound answers cross-team or missing ids with 404 (D6).
func (r *ProjectController) notFound(ctx http.Context) http.Response {
	return views.RenderError(ctx, http.StatusNotFound)
}

func projectRow(project *models.Project) views.ProjectRow {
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
