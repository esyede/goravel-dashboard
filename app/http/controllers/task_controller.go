package controllers

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// TaskController is the Tasks app (/teams/{team}/tasks; TeamApp lets it
// through only while the app works for the team). Members see the team's
// tasks; everyone but viewers adds, edits, assigns and completes them; the
// creator and the team's managers delete one.
type TaskController struct {
	tasks *services.TaskService
}

func NewTaskController() *TaskController {
	return &TaskController{tasks: services.NewTaskService()}
}

func (r *TaskController) Index(ctx http.Context) http.Response {
	return r.renderIndex(ctx, http.StatusOK, views.TaskFormData{Priority: "normal", Errors: map[string]string{}})
}

func (r *TaskController) renderIndex(ctx http.Context, status int, form views.TaskFormData) http.Response {
	team, user, role := support.Team(ctx), support.User(ctx), teamRole(ctx)
	request := ctx.Request()
	filter := services.TaskFilter{
		Status: request.Query("status"), Assignee: request.Query("assignee"), Priority: request.Query("priority"),
		Due: request.Query("due"), Query: request.Query("q"),
	}.Clean()
	today := support.Today(support.UserZone(user))
	_, total := r.tasks.List(team, user, filter, today, 1, 0)
	page, lastPage, offset, perPage := support.Paginate(ctx, total)
	rows, _ := r.tasks.List(team, user, filter, today, perPage, offset)

	var ids []uint
	for _, task := range rows {
		if task.AssigneeID != nil {
			ids = append(ids, *task.AssigneeID)
		}
	}
	if id, err := strconv.ParseUint(filter.Assignee, 10, 64); err == nil {
		ids = append(ids, uint(id))
	}
	names := services.DisplayNames(ids)

	data := views.TasksIndexData{
		Open: r.tasks.OpenCount(team), Limit: int64(services.AppLimit(team, services.AppTasks)), CanWrite: services.CanWriteApps(role),
		Status: filter.Status, Assignee: filter.Assignee, Priority: filter.Priority, Due: filter.Due, Query: filter.Query, Active: filter.Active(),
		Form: form,
		Pager: views.Pager{
			Page: page, LastPage: lastPage, Total: total, Base: fmt.Sprintf("/teams/%d/tasks", team.ID), PerPage: perPage,
			Query: url.Values{"status": {filter.Status}, "assignee": {filter.Assignee}, "priority": {filter.Priority}, "due": {filter.Due}, "q": {filter.Query}},
		},
	}
	if id, err := strconv.ParseUint(filter.Assignee, 10, 64); err == nil {
		data.AssigneeOptions = []views.Option{{Value: filter.Assignee, Label: orMember(ctx, names[uint(id)], uint(id))}}
	}
	for _, task := range rows {
		row := views.TaskRow{
			ID: task.ID, Title: task.Title, Priority: task.Priority, Done: task.CompletedAt != nil,
			CanDelete: services.CanDeleteTask(&task, user.ID, role),
		}
		if task.Description != nil {
			row.Description = *task.Description
		}
		if task.AssigneeID != nil {
			row.Assignee, row.Mine = names[*task.AssigneeID], *task.AssigneeID == user.ID
		}
		if task.DueOn != nil {
			row.DueOn = *task.DueOn
			row.Overdue = !row.Done && row.DueOn < today
			row.DueToday = !row.Done && row.DueOn == today
		}
		data.Rows = append(data.Rows, row)
	}

	p := views.NewPage(ctx)
	p.Title = p.T("apps.tasks.name")
	p.Subtitle = p.T("apps.tasks.subtitle")
	p.Crumbs = []views.Crumb{{Label: team.Name, Href: p.TeamURL("/dashboard")}, {Label: p.Title}}

	return views.Render(ctx, status, views.TasksIndex(p, data))
}

// orMember is a member's name, or "Member #id" once they are gone.
func orMember(ctx http.Context, name string, id uint) string {
	if name != "" {
		return name
	}

	return facades.Lang(ctx).Get("apps.tasks.member", translationReplace("id", strconv.FormatUint(uint64(id), 10)))
}

// Store adds a task from the New task modal; a 422 swaps the modal's form
// with the errors.
func (r *TaskController) Store(ctx http.Context) http.Response {
	team, user := support.Team(ctx), support.User(ctx)
	if !services.CanWriteApps(teamRole(ctx)) {
		return views.RenderError(ctx, http.StatusForbidden)
	}
	input := taskInput(ctx)
	if errs := r.tasks.Validate(team, input); len(errs) > 0 {
		return r.invalid(ctx, 0, input, errs)
	}

	task, err := r.tasks.Create(team, user, input)
	if errors.Is(err, services.ErrAppLimitReached) {
		support.FlashError(ctx, limitMessage(ctx, "apps.tasks.limit_reached", services.AppLimit(team, services.AppTasks)))
		return views.Redirect(ctx, tasksPath(team))
	}
	if err != nil {
		facades.Log().Error("task create: " + err.Error())
		return r.invalid(ctx, 0, input, map[string]string{"title": "app.errors.server"})
	}
	logApp(ctx, "task.created", team, services.AppTasks, map[string]any{"task": task.ID, "title": task.Title})
	support.FlashSuccess(ctx, "apps.tasks.created")

	return views.Redirect(ctx, tasksPath(team))
}

func (r *TaskController) Edit(ctx http.Context) http.Response {
	task, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if !services.CanWriteApps(teamRole(ctx)) {
		return views.RenderError(ctx, http.StatusForbidden)
	}
	form := views.TaskFormData{ID: task.ID, Title: task.Title, Priority: task.Priority, Errors: map[string]string{}}
	if task.Description != nil {
		form.Description = *task.Description
	}
	if task.AssigneeID != nil {
		form.AssigneeID = strconv.FormatUint(uint64(*task.AssigneeID), 10)
		form.AssigneeName = orMember(ctx, services.DisplayNames([]uint{*task.AssigneeID})[*task.AssigneeID], *task.AssigneeID)
	}
	if task.DueOn != nil {
		form.DueOn = *task.DueOn
	}

	return r.renderEdit(ctx, http.StatusOK, form)
}

func (r *TaskController) Update(ctx http.Context) http.Response {
	team, user := support.Team(ctx), support.User(ctx)
	task, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if !services.CanWriteApps(teamRole(ctx)) {
		return views.RenderError(ctx, http.StatusForbidden)
	}
	input := taskInput(ctx)
	if errs := r.tasks.Validate(team, input); len(errs) > 0 {
		return r.invalid(ctx, task.ID, input, errs)
	}
	err := r.tasks.Save(team, task, user, input)
	if errors.Is(err, services.ErrTaskNotFound) {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if err != nil {
		facades.Log().Error("task update: " + err.Error())
		return r.invalid(ctx, task.ID, input, map[string]string{"title": "app.errors.server"})
	}
	support.FlashSuccess(ctx, "apps.tasks.saved")

	return views.Redirect(ctx, tasksPath(team))
}

func (r *TaskController) Destroy(ctx http.Context) http.Response {
	team := support.Team(ctx)
	task, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if !services.CanDeleteTask(task, support.User(ctx).ID, teamRole(ctx)) {
		return views.RenderError(ctx, http.StatusForbidden)
	}
	if err := r.tasks.Delete(task); err != nil {
		support.FlashServiceError(ctx, err)
		return views.Redirect(ctx, tasksBack(ctx, team))
	}
	logApp(ctx, "task.deleted", team, services.AppTasks, map[string]any{"task": task.ID, "title": task.Title})
	support.FlashSuccess(ctx, "apps.tasks.deleted")

	return views.Redirect(ctx, tasksBack(ctx, team))
}

// Complete marks the task done (POST …/completion).
func (r *TaskController) Complete(ctx http.Context) http.Response {
	team := support.Team(ctx)
	task, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if !services.CanWriteApps(teamRole(ctx)) {
		return views.RenderError(ctx, http.StatusForbidden)
	}
	if err := r.tasks.Complete(task, support.User(ctx)); err != nil {
		support.FlashServiceError(ctx, err)
		return views.Redirect(ctx, tasksBack(ctx, team))
	}
	logApp(ctx, "task.completed", team, services.AppTasks, map[string]any{"task": task.ID, "title": task.Title})
	support.FlashSuccess(ctx, "apps.tasks.completed")

	return views.Redirect(ctx, tasksBack(ctx, team))
}

// Reopen opens a done task again (DELETE …/completion), within the limit.
func (r *TaskController) Reopen(ctx http.Context) http.Response {
	team := support.Team(ctx)
	task, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if !services.CanWriteApps(teamRole(ctx)) {
		return views.RenderError(ctx, http.StatusForbidden)
	}
	err := r.tasks.Reopen(team, task)
	switch {
	case errors.Is(err, services.ErrAppLimitReached):
		support.FlashError(ctx, limitMessage(ctx, "apps.tasks.limit_reached", services.AppLimit(team, services.AppTasks)))
	case err != nil:
		support.FlashServiceError(ctx, err)
	default:
		support.FlashSuccess(ctx, "apps.tasks.reopened")
	}

	return views.Redirect(ctx, tasksBack(ctx, team))
}

func (r *TaskController) find(ctx http.Context) (*models.Task, bool) {
	id, err := strconv.ParseUint(ctx.Request().Route("task"), 10, 64)
	if err != nil {
		return nil, false
	}
	task, err := r.tasks.Find(support.Team(ctx), uint(id))

	return task, err == nil
}

func (r *TaskController) renderEdit(ctx http.Context, status int, form views.TaskFormData) http.Response {
	p := views.NewPage(ctx)
	p.Title = p.T("apps.tasks.edit_title")
	p.Crumbs = []views.Crumb{{Label: p.Team.Name, Href: p.TeamURL("/dashboard")}, {Label: p.T("apps.tasks.name"), Href: p.TeamURL("/tasks")}, {Label: p.Title}}
	if views.IsHtmx(ctx) && status == http.StatusUnprocessableEntity {
		return views.Render(ctx, status, views.TaskEditForm(p, form))
	}

	return views.Render(ctx, status, views.TaskEdit(p, form))
}

// invalid shows the form again with the errors and what was typed: the
// New task modal's form, or the edit page's.
func (r *TaskController) invalid(ctx http.Context, id uint, input services.TaskInput, errs map[string]string) http.Response {
	form := views.TaskFormData{
		ID: id, Title: input.Title, Description: input.Description, Priority: input.Priority, DueOn: input.DueOn,
		Errors: map[string]string{},
	}
	if input.AssigneeID != 0 {
		form.AssigneeID = strconv.FormatUint(uint64(input.AssigneeID), 10)
		form.AssigneeName = orMember(ctx, services.DisplayNames([]uint{input.AssigneeID})[input.AssigneeID], input.AssigneeID)
	}
	lang := facades.Lang(ctx)
	for field, key := range errs {
		form.Errors[field] = lang.Get(key)
	}
	if id != 0 {
		return r.renderEdit(ctx, http.StatusUnprocessableEntity, form)
	}
	if views.IsHtmx(ctx) {
		p := views.NewPage(ctx)
		return views.Render(ctx, http.StatusUnprocessableEntity, views.TaskModalForm(p, form))
	}

	return r.renderIndex(ctx, http.StatusUnprocessableEntity, form)
}

func taskInput(ctx http.Context) services.TaskInput {
	request := ctx.Request()
	assignee, _ := strconv.ParseUint(strings.TrimSpace(request.Input("assignee_id")), 10, 64)
	priority := strings.TrimSpace(request.Input("priority"))
	if priority == "" {
		priority = "normal"
	}

	return services.TaskInput{
		Title: request.Input("title"), Description: request.Input("description"), Priority: priority,
		AssigneeID: uint(assignee), DueOn: strings.TrimSpace(request.Input("due_on")),
	}
}

func tasksPath(team *models.Team) string {
	return fmt.Sprintf("/teams/%d/tasks", team.ID)
}

// tasksBack is the task list the request came from, filters included, or
// the bare list.
func tasksBack(ctx http.Context, team *models.Team) string {
	list := tasksPath(team)
	for _, header := range []string{"HX-Current-URL", "Referer"} {
		from, err := url.Parse(ctx.Request().Header(header))
		if err != nil || from.Path != list {
			continue
		}
		if from.RawQuery != "" {
			return list + "?" + from.RawQuery
		}
		return list
	}

	return list
}
