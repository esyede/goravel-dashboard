package controllers

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

// ReminderController is the Reminders app (/teams/{team}/reminders;
// TeamApp lets it through only while the app works for the team). Members
// see the team's reminders; everyone but viewers schedules their own; the
// owner and admins also remind the whole team. The author and the team's
// managers change or delete one.
type ReminderController struct {
	reminders *services.ReminderService
}

func NewReminderController() *ReminderController {
	return &ReminderController{reminders: services.NewReminderService()}
}

func (r *ReminderController) Index(ctx http.Context) http.Response {
	return r.renderIndex(ctx, http.StatusOK, views.ReminderFormData{Audience: services.AudienceMe, Frequency: services.ReminderOnce, Errors: map[string]string{}})
}

func (r *ReminderController) renderIndex(ctx http.Context, status int, form views.ReminderFormData) http.Response {
	team, user, role := support.Team(ctx), support.User(ctx), teamRole(ctx)
	stopped := ctx.Request().Query("status") == "stopped"
	_, total := r.reminders.List(team, stopped, 1, 0)
	page, lastPage, offset, perPage := support.Paginate(ctx, total)
	rows, _ := r.reminders.List(team, stopped, perPage, offset)

	var ids []uint
	for _, reminder := range rows {
		if reminder.UserID != nil {
			ids = append(ids, *reminder.UserID)
		}
	}
	names := services.DisplayNames(ids)
	zone := support.UserZone(user)
	state := ""
	if stopped {
		state = "stopped"
	}
	data := views.RemindersIndexData{
		Active: r.reminders.ActiveCount(team), Limit: int64(services.AppLimit(team, services.AppReminders)),
		CanWrite: services.CanWriteApps(role), Status: state, Form: r.formContext(ctx, form, nil),
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: fmt.Sprintf("/teams/%d/reminders", team.ID), PerPage: perPage, Query: url.Values{"status": {state}}},
	}
	for _, reminder := range rows {
		row := views.ReminderRow{
			ID: reminder.ID, Title: reminder.Title, Frequency: reminder.Frequency, Audience: reminder.Audience,
			Next: support.StampTime(zone, reminder.NextRunAt, appDateLayout), LastSent: support.StampTime(zone, reminder.LastSentAt, appDateLayout),
			CanManage: services.CanManageReminder(&reminder, user.ID, role),
		}
		if reminder.Note != nil {
			row.Note = *reminder.Note
		}
		if reminder.UserID != nil {
			row.Author = names[*reminder.UserID]
		}
		data.Rows = append(data.Rows, row)
	}

	p := views.NewPage(ctx)
	p.Title = p.T("apps.reminders.name")
	p.Subtitle = p.T("apps.reminders.subtitle")
	p.Crumbs = []views.Crumb{{Label: team.Name, Href: p.TeamURL("/dashboard")}, {Label: p.Title}}

	return views.Render(ctx, status, views.RemindersIndex(p, data))
}

// formContext fills what the form needs besides its values: the earliest
// day, the member's zone and whether they may remind the whole team.
func (r *ReminderController) formContext(ctx http.Context, form views.ReminderFormData, existing *models.Reminder) views.ReminderFormData {
	zone := support.UserZone(support.User(ctx))
	form.Min, form.Zone = support.Today(zone), zone.String()
	form.CanAddressTeam = services.RolePermissions(teamRole(ctx)).ManageSettings || (existing != nil && existing.Audience == services.AudienceTeam)

	return form
}

// Store schedules a reminder from the New reminder modal; a 422 swaps the
// modal's form with the errors.
func (r *ReminderController) Store(ctx http.Context) http.Response {
	team, user, role := support.Team(ctx), support.User(ctx), teamRole(ctx)
	if !services.CanWriteApps(role) {
		return views.RenderError(ctx, http.StatusForbidden)
	}
	input := reminderInput(ctx)
	if errs := r.reminders.Validate(user, role, nil, input); len(errs) > 0 {
		return r.invalid(ctx, nil, input, errs)
	}

	reminder, err := r.reminders.Create(team, user, role, input)
	if errors.Is(err, services.ErrAppLimitReached) {
		support.FlashError(ctx, limitMessage(ctx, "apps.reminders.limit_reached", services.AppLimit(team, services.AppReminders)))
		return views.Redirect(ctx, remindersPath(team))
	}
	if err != nil {
		facades.Log().Error("reminder create: " + err.Error())
		return r.invalid(ctx, nil, input, map[string]string{"title": "app.errors.server"})
	}
	logApp(ctx, "reminder.created", team, services.AppReminders, map[string]any{"reminder": reminder.ID, "title": reminder.Title, "audience": reminder.Audience})
	support.FlashSuccess(ctx, "apps.reminders.created")

	return views.Redirect(ctx, remindersPath(team))
}

func (r *ReminderController) Edit(ctx http.Context) http.Response {
	reminder, ok := r.managed(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	zone := support.UserZone(support.User(ctx))
	// The start, not the next run: repeats count from it, and February would
	// turn a monthly 31st into the 28th for good.
	form := views.ReminderFormData{
		ID: reminder.ID, Title: reminder.Title, Audience: reminder.Audience, Frequency: reminder.Frequency,
		StartsAt: services.FormatReminderTime(zone, reminder.StartsAt), Stopped: reminder.NextRunAt == nil, Errors: map[string]string{},
	}
	if reminder.Note != nil {
		form.Note = *reminder.Note
	}

	return r.renderEdit(ctx, http.StatusOK, r.formContext(ctx, form, reminder))
}

func (r *ReminderController) Update(ctx http.Context) http.Response {
	team, user, role := support.Team(ctx), support.User(ctx), teamRole(ctx)
	reminder, ok := r.managed(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	input := reminderInput(ctx)
	if errs := r.reminders.Validate(user, role, reminder, input); len(errs) > 0 {
		return r.invalid(ctx, reminder, input, errs)
	}
	err := r.reminders.Save(team, reminder, user, role, input)
	if errors.Is(err, services.ErrAppLimitReached) {
		support.FlashError(ctx, limitMessage(ctx, "apps.reminders.limit_reached", services.AppLimit(team, services.AppReminders)))
		return views.Redirect(ctx, remindersPath(team))
	}
	if errors.Is(err, services.ErrReminderNotFound) {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if err != nil {
		facades.Log().Error("reminder update: " + err.Error())
		return r.invalid(ctx, reminder, input, map[string]string{"title": "app.errors.server"})
	}
	support.FlashSuccess(ctx, "apps.reminders.saved")

	return views.Redirect(ctx, remindersPath(team))
}

func (r *ReminderController) Destroy(ctx http.Context) http.Response {
	team := support.Team(ctx)
	reminder, ok := r.managed(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if err := r.reminders.Delete(reminder); err != nil {
		support.FlashServiceError(ctx, err)
		return views.Redirect(ctx, remindersPath(team))
	}
	logApp(ctx, "reminder.deleted", team, services.AppReminders, map[string]any{"reminder": reminder.ID, "title": reminder.Title})
	support.FlashSuccess(ctx, "apps.reminders.deleted")

	return views.Redirect(ctx, remindersPath(team))
}

// managed is the reminder in the route when the member may change it; a
// reminder someone else wrote reads as missing.
func (r *ReminderController) managed(ctx http.Context) (*models.Reminder, bool) {
	id, err := strconv.ParseUint(ctx.Request().Route("reminder"), 10, 64)
	if err != nil {
		return nil, false
	}
	reminder, err := r.reminders.Find(support.Team(ctx), uint(id))
	if err != nil || !services.CanManageReminder(reminder, support.User(ctx).ID, teamRole(ctx)) {
		return nil, false
	}

	return reminder, true
}

func (r *ReminderController) renderEdit(ctx http.Context, status int, form views.ReminderFormData) http.Response {
	p := views.NewPage(ctx)
	p.Title = p.T("apps.reminders.edit_title")
	p.Crumbs = []views.Crumb{{Label: p.Team.Name, Href: p.TeamURL("/dashboard")}, {Label: p.T("apps.reminders.name"), Href: p.TeamURL("/reminders")}, {Label: p.Title}}
	if views.IsHtmx(ctx) && status == http.StatusUnprocessableEntity {
		return views.Render(ctx, status, views.ReminderEditForm(p, form))
	}

	return views.Render(ctx, status, views.ReminderEdit(p, form))
}

// invalid shows the form again with the errors and what was typed.
func (r *ReminderController) invalid(ctx http.Context, existing *models.Reminder, input services.ReminderInput, errs map[string]string) http.Response {
	form := views.ReminderFormData{
		Title: input.Title, Note: input.Note, Audience: input.Audience, Frequency: input.Frequency, StartsAt: input.StartsAt,
		Errors: map[string]string{},
	}
	lang := facades.Lang(ctx)
	for field, key := range errs {
		form.Errors[field] = lang.Get(key)
	}
	if existing != nil {
		form.ID, form.Stopped = existing.ID, existing.NextRunAt == nil
		return r.renderEdit(ctx, http.StatusUnprocessableEntity, r.formContext(ctx, form, existing))
	}
	if views.IsHtmx(ctx) {
		return views.Render(ctx, http.StatusUnprocessableEntity, views.ReminderModalForm(views.NewPage(ctx), r.formContext(ctx, form, nil)))
	}

	return r.renderIndex(ctx, http.StatusUnprocessableEntity, form)
}

func reminderInput(ctx http.Context) services.ReminderInput {
	request := ctx.Request()

	return services.ReminderInput{
		Title: request.Input("title"), Note: request.Input("note"),
		Audience: request.Input("audience", services.AudienceMe), Frequency: request.Input("frequency", services.ReminderOnce),
		StartsAt: request.Input("starts_at"),
	}
}

func remindersPath(team *models.Team) string {
	return fmt.Sprintf("/teams/%d/reminders", team.ID)
}
