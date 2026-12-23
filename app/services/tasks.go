package services

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// The Tasks app: a team's to-dos with an assignee, a priority and a due
// day. The assignee is told when a task is given to them, and once when it
// falls due (the day starting in their own timezone). Every member but a
// viewer adds, edits and completes tasks; the creator and the team's
// managers delete one.

const (
	TaskTitleMax       = 200
	TaskDescriptionMax = 5000
	// taskDayLayout is due_on and the <input type="date"> value.
	taskDayLayout = "2006-01-02"
	// taskDueBatch caps one notify-due run; the next run takes the rest.
	taskDueBatch = 500
)

var TaskPriorities = []string{"low", "normal", "high"}

var ErrTaskNotFound = errors.New("apps.tasks.not_found")

// TaskInput is the task form. AssigneeID 0 leaves it unassigned; DueOn is
// YYYY-MM-DD or "".
type TaskInput struct {
	Title       string
	Description string
	Priority    string
	AssigneeID  uint
	DueOn       string
}

// TaskFilter narrows the list; unknown values are dropped by Clean.
type TaskFilter struct {
	Status   string // "" (open) | done | all
	Assignee string // "" | me | none | a member's id
	Priority string
	Due      string // "" | overdue | today | week
	Query    string
}

// Clean drops values the list does not know, so a stale link still lists.
func (f TaskFilter) Clean() TaskFilter {
	if f.Status != "done" && f.Status != "all" {
		f.Status = ""
	}
	if _, err := strconv.ParseUint(f.Assignee, 10, 64); err != nil && f.Assignee != "me" && f.Assignee != "none" {
		f.Assignee = ""
	}
	if !slices.Contains(TaskPriorities, f.Priority) {
		f.Priority = ""
	}
	if f.Due != "overdue" && f.Due != "today" && f.Due != "week" {
		f.Due = ""
	}
	f.Query = strings.TrimSpace(f.Query)
	if runes := []rune(f.Query); len(runes) > 100 {
		f.Query = string(runes[:100])
	}

	return f
}

// Active reports whether anything narrows the list.
func (f TaskFilter) Active() bool {
	return f.Status != "" || f.Assignee != "" || f.Priority != "" || f.Due != "" || f.Query != ""
}

type TaskService struct{}

func NewTaskService() *TaskService {
	return &TaskService{}
}

// Validate checks the form and returns field → lang key. The assignee must
// be a member of the team.
func (r *TaskService) Validate(team *models.Team, input TaskInput) map[string]string {
	errs := map[string]string{}
	title := strings.TrimSpace(input.Title)
	switch {
	case title == "":
		errs["title"] = "apps.tasks.errors.title_required"
	case utf8.RuneCountInString(title) > TaskTitleMax:
		errs["title"] = "apps.tasks.errors.title_long"
	}
	if utf8.RuneCountInString(strings.TrimSpace(input.Description)) > TaskDescriptionMax {
		errs["description"] = "apps.tasks.errors.description_long"
	}
	if !slices.Contains(TaskPriorities, input.Priority) {
		errs["priority"] = "apps.tasks.errors.priority"
	}
	if input.AssigneeID != 0 && r.Assignable(team, input.AssigneeID) == nil {
		errs["assignee_id"] = "apps.tasks.errors.assignee"
	}
	if input.DueOn != "" {
		if _, err := time.Parse(taskDayLayout, input.DueOn); err != nil {
			errs["due_on"] = "apps.tasks.errors.due_on"
		}
	}

	return errs
}

// Assignable is the team's member id, to assign a task to; nil otherwise.
func (r *TaskService) Assignable(team *models.Team, id uint) *models.User {
	user := userByID(id)
	if user == nil || RoleFor(team, user) == "" {
		return nil
	}

	return user
}

// OpenCount is how many tasks of the team are not done.
func (r *TaskService) OpenCount(team *models.Team) int64 {
	return countOpenTasks(facades.Orm().Query(), team.ID)
}

func countOpenTasks(query orm.Query, teamID uint) int64 {
	count, _ := query.Model(&models.Task{}).Where("team_id", teamID).WhereNull("completed_at").Count()

	return count
}

// List is one page of the team's tasks and the total. today is the
// viewer's day, for the due filters.
func (r *TaskService) List(team *models.Team, viewer *models.User, filter TaskFilter, today string, limit, offset int) ([]models.Task, int64) {
	query := facades.Orm().Query().Model(&models.Task{}).Where("team_id", team.ID)
	switch filter.Status {
	case "":
		query = query.WhereNull("completed_at")
	case "done":
		query = query.WhereNotNull("completed_at")
	}
	switch filter.Assignee {
	case "":
	case "me":
		query = query.Where("assignee_id", viewer.ID)
	case "none":
		query = query.WhereNull("assignee_id")
	default:
		id, _ := strconv.ParseUint(filter.Assignee, 10, 64)
		query = query.Where("assignee_id", id)
	}
	if filter.Priority != "" {
		query = query.Where("priority", filter.Priority)
	}
	switch filter.Due {
	case "overdue":
		query = query.Where("due_on < ?", today)
	case "today":
		query = query.Where("due_on", today)
	case "week":
		query = query.Where("due_on >= ?", today).Where("due_on <= ?", addDays(today, 6))
	}
	if filter.Query != "" {
		like := "%" + support.EscapeLike(filter.Query) + "%"
		query = query.Where("(LOWER(title) LIKE LOWER(?) ESCAPE '!' OR LOWER(description) LIKE LOWER(?) ESCAPE '!')", like, like)
	}

	total, _ := query.Count()
	if filter.Status == "done" {
		query = query.OrderByDesc("completed_at")
	}
	var rows []models.Task
	_ = query.OrderByDesc("id").Limit(limit).Offset(offset).Get(&rows)

	return rows, total
}

func addDays(day string, days int) string {
	parsed, err := time.Parse(taskDayLayout, day)
	if err != nil {
		return day
	}

	return parsed.AddDate(0, 0, days).Format(taskDayLayout)
}

// Find is one of the team's tasks.
func (r *TaskService) Find(team *models.Team, id uint) (*models.Task, error) {
	var task models.Task
	if err := facades.Orm().Query().Where("id", id).Where("team_id", team.ID).FirstOrFail(&task); err != nil {
		return nil, ErrTaskNotFound
	}

	return &task, nil
}

// Create stores a task within the team's open-task limit
// (ErrAppLimitReached) and tells the assignee.
func (r *TaskService) Create(team *models.Team, actor *models.User, input TaskInput) (*models.Task, error) {
	limit := int64(AppLimit(team, AppTasks))
	task := models.Task{TeamID: team.ID, CreatedBy: &actor.ID}
	fillTask(&task, input)
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		if err := lockTeamRow(tx, team.ID); err != nil {
			return err
		}
		if countOpenTasks(tx, team.ID) >= limit {
			return ErrAppLimitReached
		}
		if err := tx.Create(&task); err != nil {
			return fmt.Errorf("create task: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	r.tellAssignee(team, &task, actor)

	return &task, nil
}

// Save stores an edit (ErrTaskNotFound once deleted). A new assignee or due day is told again when the
// task falls due; a new assignee hears about it now.
func (r *TaskService) Save(team *models.Team, task *models.Task, actor *models.User, input TaskInput) error {
	before := *task
	fillTask(task, input)
	reassigned := !sameID(before.AssigneeID, task.AssigneeID)
	// Only the form's columns: a whole-row save would undo a completion or a
	// due notice from meanwhile, and bring a deleted task back.
	columns := map[string]any{
		"title": task.Title, "description": task.Description, "priority": task.Priority,
		"assignee_id": task.AssigneeID, "due_on": task.DueOn, "updated_at": carbon.NewDateTime(carbon.Now()),
	}
	if reassigned || !sameDay(before.DueOn, task.DueOn) {
		task.DueNotifiedAt = nil
		columns["due_notified_at"] = nil
	}
	result, err := facades.Orm().Query().Table("tasks").Where("id", task.ID).Update(columns)
	if err != nil {
		return fmt.Errorf("save task %d: %w", task.ID, err)
	}
	if result.RowsAffected == 0 && !rowExists(facades.Orm().Query(), "tasks", task.ID) {
		return ErrTaskNotFound
	}
	if reassigned {
		r.tellAssignee(team, task, actor)
	}

	return nil
}

func fillTask(task *models.Task, input TaskInput) {
	task.Title = strings.TrimSpace(input.Title)
	task.Description = nil
	if description := strings.TrimSpace(input.Description); description != "" {
		task.Description = &description
	}
	task.Priority = input.Priority
	task.AssigneeID = nil
	if input.AssigneeID != 0 {
		id := input.AssigneeID
		task.AssigneeID = &id
	}
	task.DueOn = nil
	if input.DueOn != "" {
		day := input.DueOn
		task.DueOn = &day
	}
}

func sameID(a, b *uint) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func sameDay(a, b *string) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// Complete marks the task done.
func (r *TaskService) Complete(task *models.Task, actor *models.User) error {
	if task.CompletedAt != nil {
		return nil
	}
	now := carbon.NewDateTime(carbon.Now())
	if _, err := facades.Orm().Query().Table("tasks").Where("id", task.ID).WhereNull("completed_at").
		Update(map[string]any{"completed_at": now, "completed_by": actor.ID}); err != nil {
		return fmt.Errorf("complete task %d: %w", task.ID, err)
	}
	task.CompletedAt, task.CompletedBy = now, &actor.ID

	return nil
}

// Reopen opens a done task again, within the open-task limit
// (ErrAppLimitReached).
func (r *TaskService) Reopen(team *models.Team, task *models.Task) error {
	if task.CompletedAt == nil {
		return nil
	}
	limit := int64(AppLimit(team, AppTasks))
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		if err := lockTeamRow(tx, team.ID); err != nil {
			return err
		}
		if countOpenTasks(tx, team.ID) >= limit {
			return ErrAppLimitReached
		}
		if _, err := tx.Table("tasks").Where("id", task.ID).
			Update(map[string]any{"completed_at": nil, "completed_by": nil}); err != nil {
			return fmt.Errorf("reopen task %d: %w", task.ID, err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	task.CompletedAt, task.CompletedBy = nil, nil

	return nil
}

// Delete removes a task.
func (r *TaskService) Delete(task *models.Task) error {
	if _, err := facades.Orm().Query().Delete(task); err != nil {
		return fmt.Errorf("delete task %d: %w", task.ID, err)
	}

	return nil
}

// CanDeleteTask: the creator and the team's managers.
func CanDeleteTask(task *models.Task, userID uint, role string) bool {
	return ManagesApps(role) || (CanWriteApps(role) && task.CreatedBy != nil && *task.CreatedBy == userID)
}

// unassignTasks leaves a departing member's tasks in the team unassigned.
func unassignTasks(tx orm.Query, teamID, userID uint) error {
	if _, err := tx.Table("tasks").Where("team_id", teamID).Where("assignee_id", userID).
		Update("assignee_id", nil); err != nil {
		return fmt.Errorf("unassign tasks: %w", err)
	}

	return nil
}

// NotifyDue tells assignees about the open tasks due today or overdue in
// their timezone, once per task (due_notified_at claims it, so several
// instances never tell twice). It answers how many were told.
func (r *TaskService) NotifyDue() (int, error) {
	// No zone is more than a day ahead of UTC.
	horizon := carbon.Now().AddDay().ToDateString()
	var due []models.Task
	if err := facades.Orm().Query().WhereNull("completed_at").WhereNull("due_notified_at").WhereNotNull("assignee_id").
		Where("due_on <= ?", horizon).OrderBy("due_on").OrderBy("id").Limit(taskDueBatch).Get(&due); err != nil {
		return 0, fmt.Errorf("due tasks: %w", err)
	}

	told := 0
	teams := map[uint]*models.Team{}
	assignees := map[uint]*models.User{}
	if len(due) > 0 {
		ids := make([]uint, 0, len(due))
		for i := range due {
			ids = append(ids, *due[i].AssigneeID)
		}
		var rows []models.User
		if err := facades.Orm().Query().WhereIn("id", toAny(ids)).Get(&rows); err != nil {
			return 0, fmt.Errorf("due task assignees: %w", err)
		}
		for i := range rows {
			assignees[rows[i].ID] = &rows[i]
		}
	}
	for i := range due {
		task := &due[i]
		assignee := assignees[*task.AssigneeID]
		if assignee == nil {
			continue
		}
		today := support.Today(support.UserZone(assignee))
		if *task.DueOn > today {
			continue // not yet in their timezone
		}
		claimed, err := facades.Orm().Query().Table("tasks").Where("id", task.ID).WhereNull("due_notified_at").
			Update("due_notified_at", carbon.NewDateTime(carbon.Now()))
		if err != nil {
			return told, fmt.Errorf("claim task %d: %w", task.ID, err)
		}
		team, ok := teams[task.TeamID]
		if !ok {
			team = teamByID(task.TeamID)
			teams[task.TeamID] = team
		}
		if claimed.RowsAffected == 0 || team == nil || assignee.SuspendedAt != nil || !AppEnabled(nil, team, AppTasks) {
			continue
		}
		kind := "apps.task_overdue"
		if *task.DueOn == today {
			kind = "apps.task_due"
		}
		notify(assignee, kind, map[string]string{"task": task.Title, "team": team.Name}, map[string]any{"url": tasksURL(team)})
		told++
	}

	return told, nil
}

func (r *TaskService) tellAssignee(team *models.Team, task *models.Task, actor *models.User) {
	if task.AssigneeID == nil || *task.AssigneeID == actor.ID {
		return
	}
	assignee := userByID(*task.AssigneeID)
	if assignee == nil {
		return
	}
	notify(assignee, "apps.task_assigned", map[string]string{"name": displayName(actor), "task": task.Title, "team": team.Name},
		map[string]any{"url": tasksURL(team)})
}

func tasksURL(team *models.Team) string {
	return fmt.Sprintf("/teams/%d/tasks?assignee=me", team.ID)
}

func teamByID(id uint) *models.Team {
	var team models.Team
	if err := facades.Orm().Query().Where("id", id).FirstOrFail(&team); err != nil {
		return nil
	}

	return &team
}

// displayName is the member's name, else their email.
func displayName(user *models.User) string {
	if user.Name != "" {
		return user.Name
	}

	return user.Email
}
