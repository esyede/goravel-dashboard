package controllers

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/translation"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/app/views"
)

const (
	appDateLayout = "Y-m-d H:i"
	// noteExcerpt is how much of a note its card shows.
	noteExcerpt = 180
)

// NoteController is the Notes app (/teams/{team}/notes; TeamApp lets it
// through only while the app works for the team). Members read the team's
// notes; everyone but viewers writes and edits them; the author and the
// team's managers delete one.
type NoteController struct {
	notes *services.NoteService
}

func NewNoteController() *NoteController {
	return &NoteController{notes: services.NewNoteService()}
}

// teamRole is the member's role in the current team (TeamAccess).
func teamRole(ctx http.Context) string {
	role, _ := ctx.Value("teamRole").(string)

	return role
}

func (r *NoteController) Index(ctx http.Context) http.Response {
	team, user := support.Team(ctx), support.User(ctx)
	filter := services.NoteFilter{Query: ctx.Request().Query("q")}
	pinned := r.notes.Pinned(team, filter)
	_, total := r.notes.List(team, filter, 1, 0)
	page, lastPage, offset, perPage := support.Paginate(ctx, total)
	rows, _ := r.notes.List(team, filter, perPage, offset)

	p := r.page(ctx, "")
	p.Subtitle = p.T("apps.notes.subtitle")
	data := views.NotesIndexData{
		Count: r.notes.Count(team), Limit: int64(services.AppLimit(team, services.AppNotes)), CanWrite: services.CanWriteApps(teamRole(ctx)),
		Query: filter.Query, Pinned: noteCards(user, pinned), Notes: noteCards(user, rows),
		Pager: views.Pager{Page: page, LastPage: lastPage, Total: total, Base: p.TeamURL("/notes"), Query: url.Values{"q": {filter.Query}}, PerPage: perPage},
	}

	return views.Render(ctx, http.StatusOK, views.NotesIndex(p, data))
}

func noteCards(viewer *models.User, rows []models.Note) []views.NoteCard {
	var ids []uint
	for _, row := range rows {
		if row.UpdatedBy != nil {
			ids = append(ids, *row.UpdatedBy)
		}
	}
	names := services.DisplayNames(ids)
	zone := support.UserZone(viewer)
	cards := make([]views.NoteCard, 0, len(rows))
	for _, row := range rows {
		card := views.NoteCard{
			ID: row.ID, Title: row.Title, Pinned: row.PinnedAt != nil,
			Excerpt: services.NewsExcerpt(services.NewsPlainText(row.Body, services.NewsFormatHTML), noteExcerpt),
			Updated: support.StampTime(zone, row.UpdatedAt, appDateLayout),
		}
		if row.UpdatedBy != nil {
			card.By = names[*row.UpdatedBy]
		}
		cards = append(cards, card)
	}

	return cards
}

func (r *NoteController) Create(ctx http.Context) http.Response {
	if !services.CanWriteApps(teamRole(ctx)) {
		return views.RenderError(ctx, http.StatusForbidden)
	}

	return r.renderForm(ctx, http.StatusOK, views.NoteForm{Errors: map[string]string{}})
}

func (r *NoteController) Store(ctx http.Context) http.Response {
	team, user := support.Team(ctx), support.User(ctx)
	if !services.CanWriteApps(teamRole(ctx)) {
		return views.RenderError(ctx, http.StatusForbidden)
	}
	input := noteInput(ctx)
	if errs := r.notes.Validate(input); len(errs) > 0 {
		return r.invalid(ctx, 0, input, errs)
	}

	note, err := r.notes.Create(team, user, input)
	if errors.Is(err, services.ErrAppLimitReached) {
		support.FlashError(ctx, limitMessage(ctx, "apps.notes.limit_reached", services.AppLimit(team, services.AppNotes)))
		return views.Redirect(ctx, fmt.Sprintf("/teams/%d/notes", team.ID))
	}
	if err != nil {
		facades.Log().Error("note create: " + err.Error())
		return r.invalid(ctx, 0, input, map[string]string{"title": "app.errors.server"})
	}
	logApp(ctx, "note.created", team, services.AppNotes, map[string]any{"note": note.ID, "title": note.Title})
	support.FlashSuccess(ctx, "apps.notes.created")

	return views.Redirect(ctx, noteURL(team, note.ID))
}

func (r *NoteController) Show(ctx http.Context) http.Response {
	note, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	user, role := support.User(ctx), teamRole(ctx)
	var ids []uint
	for _, id := range []*uint{note.UserID, note.UpdatedBy} {
		if id != nil {
			ids = append(ids, *id)
		}
	}
	names := services.DisplayNames(ids)
	zone := support.UserZone(user)
	view := views.NoteView{
		ID: note.ID, Title: note.Title, Body: services.SanitizeNewsHTML(note.Body), Pinned: note.PinnedAt != nil,
		Created: support.StampTime(zone, note.CreatedAt, appDateLayout), Updated: support.StampTime(zone, note.UpdatedAt, appDateLayout),
		Edited: note.UpdatedAt != nil && note.CreatedAt != nil && note.UpdatedAt.Gt(note.CreatedAt.Carbon),
	}
	if note.UserID != nil {
		view.Author = names[*note.UserID]
	}
	if note.UpdatedBy != nil {
		view.Editor = names[*note.UpdatedBy]
	}

	p := r.page(ctx, note.Title)
	data := views.NoteShowData{Note: view, CanWrite: services.CanWriteApps(role), CanDelete: services.CanDeleteNote(note, user.ID, role)}

	return views.Render(ctx, http.StatusOK, views.NoteShow(p, data))
}

func (r *NoteController) Edit(ctx http.Context) http.Response {
	note, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if !services.CanWriteApps(teamRole(ctx)) {
		return views.RenderError(ctx, http.StatusForbidden)
	}

	return r.renderForm(ctx, http.StatusOK, views.NoteForm{ID: note.ID, Title: note.Title, Body: services.SanitizeNewsHTML(note.Body), Errors: map[string]string{}})
}

func (r *NoteController) Update(ctx http.Context) http.Response {
	note, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if !services.CanWriteApps(teamRole(ctx)) {
		return views.RenderError(ctx, http.StatusForbidden)
	}
	input := noteInput(ctx)
	if errs := r.notes.Validate(input); len(errs) > 0 {
		return r.invalid(ctx, note.ID, input, errs)
	}
	err := r.notes.Save(note, support.User(ctx), input)
	if errors.Is(err, services.ErrNoteNotFound) {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if err != nil {
		facades.Log().Error("note update: " + err.Error())
		return r.invalid(ctx, note.ID, input, map[string]string{"title": "app.errors.server"})
	}
	support.FlashSuccess(ctx, "apps.notes.saved")

	return views.Redirect(ctx, noteURL(support.Team(ctx), note.ID))
}

func (r *NoteController) Destroy(ctx http.Context) http.Response {
	team := support.Team(ctx)
	note, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if !services.CanDeleteNote(note, support.User(ctx).ID, teamRole(ctx)) {
		return views.RenderError(ctx, http.StatusForbidden)
	}
	if err := r.notes.Delete(note); err != nil {
		support.FlashServiceError(ctx, err)
		return views.Redirect(ctx, noteURL(team, note.ID))
	}
	logApp(ctx, "note.deleted", team, services.AppNotes, map[string]any{"note": note.ID, "title": note.Title})
	support.FlashSuccess(ctx, "apps.notes.deleted")

	return views.Redirect(ctx, fmt.Sprintf("/teams/%d/notes", team.ID))
}

// Pin pins the note (POST) or unpins it (DELETE).
func (r *NoteController) Pin(ctx http.Context) http.Response {
	team := support.Team(ctx)
	note, ok := r.find(ctx)
	if !ok {
		return views.RenderError(ctx, http.StatusNotFound)
	}
	if !services.CanWriteApps(teamRole(ctx)) {
		return views.RenderError(ctx, http.StatusForbidden)
	}
	pinned := ctx.Request().Method() != http.MethodDelete
	if err := r.notes.Pin(note, pinned); err != nil {
		support.FlashServiceError(ctx, err)
		return views.Redirect(ctx, noteURL(team, note.ID))
	}
	message := "apps.notes.unpinned"
	if pinned {
		message = "apps.notes.pinned"
	}
	support.FlashSuccess(ctx, message)

	return views.Redirect(ctx, fmt.Sprintf("/teams/%d/notes", team.ID))
}

func (r *NoteController) find(ctx http.Context) (*models.Note, bool) {
	id, err := strconv.ParseUint(ctx.Request().Route("note"), 10, 64)
	if err != nil {
		return nil, false
	}
	note, err := r.notes.Find(support.Team(ctx), uint(id))

	return note, err == nil
}

func (r *NoteController) page(ctx http.Context, title string) *views.Page {
	p := views.NewPage(ctx)
	p.Title = p.T("apps.notes.name")
	p.Crumbs = []views.Crumb{{Label: p.Team.Name, Href: p.TeamURL("/dashboard")}, {Label: p.Title}}
	if title != "" {
		p.Crumbs[1].Href = p.TeamURL("/notes")
		p.Crumbs = append(p.Crumbs, views.Crumb{Label: title})
		p.Title, p.DocTitle = title, title
	}

	return p
}

func (r *NoteController) renderForm(ctx http.Context, status int, form views.NoteForm) http.Response {
	title := "apps.notes.new"
	if form.ID != 0 {
		title = "apps.notes.edit_title"
	}
	p := views.NewPage(ctx)
	p.Title = p.T(title)
	p.Crumbs = []views.Crumb{{Label: p.Team.Name, Href: p.TeamURL("/dashboard")}, {Label: p.T("apps.notes.name"), Href: p.TeamURL("/notes")}, {Label: p.Title}}
	if views.IsHtmx(ctx) && status == http.StatusUnprocessableEntity {
		return views.Render(ctx, status, views.NoteFormFields(p, form))
	}

	return views.Render(ctx, status, views.NoteFormPage(p, form))
}

// invalid shows the form again with the errors; the body comes back
// sanitized, as it would be stored.
func (r *NoteController) invalid(ctx http.Context, id uint, input services.NoteInput, errs map[string]string) http.Response {
	form := views.NoteForm{ID: id, Title: input.Title, Body: services.SanitizeNewsHTML(input.Body), Errors: map[string]string{}}
	lang := facades.Lang(ctx)
	for field, key := range errs {
		form.Errors[field] = lang.Get(key)
	}

	return r.renderForm(ctx, http.StatusUnprocessableEntity, form)
}

func noteInput(ctx http.Context) services.NoteInput {
	return services.NoteInput{Title: ctx.Request().Input("title"), Body: ctx.Request().Input("body")}
}

func noteURL(team *models.Team, id uint) string {
	return fmt.Sprintf("/teams/%d/notes/%d", team.ID, id)
}

// limitMessage is an app's "limit reached" toast with the limit filled in.
func limitMessage(ctx http.Context, key string, limit int) string {
	return facades.Lang(ctx).Get(key, translation.Option{Replace: map[string]string{"n": strconv.Itoa(limit)}})
}

func translationReplace(key, value string) translation.Option {
	return translation.Option{Replace: map[string]string{key: value}}
}
