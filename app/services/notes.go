package services

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// The Notes app: rich-text notes shared by a team. Every member but a
// viewer writes and edits them; the author and the team's managers delete.

const (
	NoteTitleMax = 200
	// NoteBodyMax is the longest body kept, in bytes of sanitized HTML.
	NoteBodyMax = 100000
)

var ErrNoteNotFound = errors.New("apps.notes.not_found")

// NoteInput is the note form.
type NoteInput struct {
	Title string
	Body  string
}

// NoteFilter narrows the list.
type NoteFilter struct {
	Query string
}

type NoteService struct{}

func NewNoteService() *NoteService {
	return &NoteService{}
}

// Validate checks the form and returns field → lang key; the body may be
// empty and is measured once sanitized.
func (r *NoteService) Validate(input NoteInput) map[string]string {
	errs := map[string]string{}
	title := strings.TrimSpace(input.Title)
	switch {
	case title == "":
		errs["title"] = "apps.notes.errors.title_required"
	case utf8.RuneCountInString(title) > NoteTitleMax:
		errs["title"] = "apps.notes.errors.title_long"
	}
	if len(SanitizeNewsHTML(input.Body)) > NoteBodyMax {
		errs["body"] = "apps.notes.errors.body_long"
	}

	return errs
}

// Count is how many notes the team keeps.
func (r *NoteService) Count(team *models.Team) int64 {
	return countNotes(facades.Orm().Query(), team.ID)
}

func countNotes(query orm.Query, teamID uint) int64 {
	count, _ := query.Model(&models.Note{}).Where("team_id", teamID).Count()

	return count
}

// List is one page of the team's notes besides the pinned ones, recently
// edited first, and their total.
func (r *NoteService) List(team *models.Team, filter NoteFilter, limit, offset int) ([]models.Note, int64) {
	query := r.search(team, filter).WhereNull("pinned_at")
	total, _ := query.Count()
	var rows []models.Note
	_ = query.OrderByDesc("updated_at").OrderByDesc("id").Limit(limit).Offset(offset).Get(&rows)

	return rows, total
}

// Pinned are the team's pinned notes matching the filter, last pinned first.
func (r *NoteService) Pinned(team *models.Team, filter NoteFilter) []models.Note {
	var rows []models.Note
	_ = r.search(team, filter).WhereNotNull("pinned_at").OrderByDesc("pinned_at").Limit(50).Get(&rows)

	return rows
}

func (r *NoteService) search(team *models.Team, filter NoteFilter) orm.Query {
	query := facades.Orm().Query().Model(&models.Note{}).Where("team_id", team.ID)
	if q := strings.TrimSpace(filter.Query); q != "" {
		like := "%" + support.EscapeLike(q) + "%"
		query = query.Where("(LOWER(title) LIKE LOWER(?) ESCAPE '!' OR LOWER(body) LIKE LOWER(?) ESCAPE '!')", like, like)
	}

	return query
}

// Find is one of the team's notes.
func (r *NoteService) Find(team *models.Team, id uint) (*models.Note, error) {
	var note models.Note
	if err := facades.Orm().Query().Where("id", id).Where("team_id", team.ID).FirstOrFail(&note); err != nil {
		return nil, ErrNoteNotFound
	}

	return &note, nil
}

// Create stores a note within the team's limit (ErrAppLimitReached).
func (r *NoteService) Create(team *models.Team, author *models.User, input NoteInput) (*models.Note, error) {
	limit := int64(AppLimit(team, AppNotes))
	note := models.Note{
		TeamID: team.ID, UserID: &author.ID, UpdatedBy: &author.ID,
		Title: strings.TrimSpace(input.Title), Body: SanitizeNewsHTML(input.Body),
	}
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		if err := lockTeamRow(tx, team.ID); err != nil {
			return err
		}
		if countNotes(tx, team.ID) >= limit {
			return ErrAppLimitReached
		}
		if err := tx.Create(&note); err != nil {
			return fmt.Errorf("create note: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &note, nil
}

// Save stores an edit (ErrNoteNotFound once deleted).
func (r *NoteService) Save(note *models.Note, editor *models.User, input NoteInput) error {
	note.Title, note.Body, note.UpdatedBy = strings.TrimSpace(input.Title), SanitizeNewsHTML(input.Body), &editor.ID
	// Only the form's columns: a whole-row save would undo a pin from
	// meanwhile and bring a deleted note back.
	result, err := facades.Orm().Query().Table("notes").Where("id", note.ID).Update(map[string]any{
		"title": note.Title, "body": note.Body, "updated_by": editor.ID, "updated_at": carbon.NewDateTime(carbon.Now()),
	})
	if err != nil {
		return fmt.Errorf("save note %d: %w", note.ID, err)
	}
	if result.RowsAffected == 0 && !rowExists(facades.Orm().Query(), "notes", note.ID) {
		return ErrNoteNotFound
	}

	return nil
}

// Pin pins or unpins a note; pinning does not count as an edit.
func (r *NoteService) Pin(note *models.Note, pinned bool) error {
	if (note.PinnedAt != nil) == pinned {
		return nil
	}
	var at *carbon.DateTime
	if pinned {
		at = carbon.NewDateTime(carbon.Now())
	}
	if _, err := facades.Orm().Query().Table("notes").Where("id", note.ID).Update("pinned_at", at); err != nil {
		return fmt.Errorf("pin note %d: %w", note.ID, err)
	}
	note.PinnedAt = at

	return nil
}

// Delete removes a note.
func (r *NoteService) Delete(note *models.Note) error {
	if _, err := facades.Orm().Query().Delete(note); err != nil {
		return fmt.Errorf("delete note %d: %w", note.ID, err)
	}

	return nil
}

// CanWriteApps: every member but a viewer writes in the team's apps.
func CanWriteApps(role string) bool {
	return role != "" && role != RoleViewer
}

// ManagesApps: the owner and admins manage everything in the team's apps.
func ManagesApps(role string) bool {
	return role == RoleOwner || role == RoleAdmin
}

// CanDeleteNote: the author and the team's managers.
func CanDeleteNote(note *models.Note, userID uint, role string) bool {
	return ManagesApps(role) || (CanWriteApps(role) && note.UserID != nil && *note.UserID == userID)
}
