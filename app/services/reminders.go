package services

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/jobs"
	"goravel/app/models"
	"goravel/app/support"
)

// The Reminders app: messages a team schedules once or on repeat, sent in
// the app and by email to their author or to the whole team.
//
// reminders:send claims each due reminder by moving its next_run_at on (so
// overlapping runs never send twice), then queues one delivery per
// recipient (so a retried job never repeats the others).

const (
	ReminderOnce     = "once"
	AudienceMe       = "me"
	AudienceTeam     = "team"
	ReminderTitleMax = 200
	ReminderNoteMax  = 1000
	// ReminderTimeLayout is the <input type="datetime-local"> value.
	ReminderTimeLayout = "2006-01-02T15:04"
	// reminderBatch is how many due reminders one run claims; the rest wait
	// for the next minute.
	reminderBatch = 200
)

var (
	ReminderFrequencies = []string{ReminderOnce, "daily", "weekly", "monthly"}
	ReminderAudiences   = []string{AudienceMe, AudienceTeam}

	ErrReminderNotFound = errors.New("apps.reminders.not_found")
)

func init() {
	jobs.DeliverReminderHandler = deliverReminder
}

// ReminderInput is the reminder form. StartsAt is the datetime-local value,
// read in the author's timezone.
type ReminderInput struct {
	Title     string
	Note      string
	Audience  string
	Frequency string
	StartsAt  string
}

// reminderPlan is a validated form: the first occurrence in UTC and the
// zone its repeats follow.
type reminderPlan struct {
	ReminderInput
	zone     *time.Location
	startsAt time.Time
}

type ReminderService struct{}

func NewReminderService() *ReminderService {
	return &ReminderService{}
}

// Validate checks the form for the author (role is theirs in the team;
// existing is the reminder being edited, or nil) and returns field → lang
// key. Reminding the whole team takes a manager, unless the reminder
// already did.
func (r *ReminderService) Validate(author *models.User, role string, existing *models.Reminder, input ReminderInput) map[string]string {
	_, errs := r.plan(author, role, existing, input)

	return errs
}

func (r *ReminderService) plan(author *models.User, role string, existing *models.Reminder, input ReminderInput) (reminderPlan, map[string]string) {
	errs := map[string]string{}
	plan := reminderPlan{ReminderInput: input, zone: support.UserZone(author)}
	title := strings.TrimSpace(input.Title)
	switch {
	case title == "":
		errs["title"] = "apps.reminders.errors.title_required"
	case utf8.RuneCountInString(title) > ReminderTitleMax:
		errs["title"] = "apps.reminders.errors.title_long"
	}
	if utf8.RuneCountInString(strings.TrimSpace(input.Note)) > ReminderNoteMax {
		errs["note"] = "apps.reminders.errors.note_long"
	}
	kept := existing != nil && existing.Audience == input.Audience
	switch {
	case !slices.Contains(ReminderAudiences, input.Audience):
		errs["audience"] = "apps.reminders.errors.audience"
	case input.Audience == AudienceTeam && !RolePermissions(role).ManageSettings && !kept:
		errs["audience"] = "apps.reminders.errors.audience_team"
	}
	if !slices.Contains(ReminderFrequencies, input.Frequency) {
		errs["frequency"] = "apps.reminders.errors.frequency"
	}
	starts := support.ParseInZone(plan.zone, strings.TrimSpace(input.StartsAt), ReminderTimeLayout)
	switch {
	case starts == nil:
		errs["starts_at"] = "apps.reminders.errors.starts_at"
	case input.Frequency == ReminderOnce && !starts.StdTime().After(carbon.Now().StdTime()):
		errs["starts_at"] = "apps.reminders.errors.past"
	default:
		plan.startsAt = starts.StdTime().UTC()
	}

	return plan, errs
}

// FormatReminderTime renders a stored time for the datetime-local input.
func FormatReminderTime(loc *time.Location, at *carbon.DateTime) string {
	if at == nil {
		return ""
	}

	return at.StdTime().In(loc).Format(ReminderTimeLayout)
}

// ActiveCount is how many of the team's reminders are still to be sent;
// they count against the limit.
func (r *ReminderService) ActiveCount(team *models.Team) int64 {
	return countActiveReminders(facades.Orm().Query(), team.ID)
}

func countActiveReminders(query orm.Query, teamID uint) int64 {
	count, _ := query.Model(&models.Reminder{}).Where("team_id", teamID).WhereNotNull("next_run_at").Count()

	return count
}

// List is one page of the team's reminders, scheduled (soonest first) or
// stopped (last sent first), and the total.
func (r *ReminderService) List(team *models.Team, stopped bool, limit, offset int) ([]models.Reminder, int64) {
	query := facades.Orm().Query().Model(&models.Reminder{}).Where("team_id", team.ID)
	if stopped {
		query = query.WhereNull("next_run_at")
	} else {
		query = query.WhereNotNull("next_run_at")
	}
	total, _ := query.Count()
	if stopped {
		query = query.OrderByDesc("updated_at")
	} else {
		query = query.OrderBy("next_run_at")
	}
	var rows []models.Reminder
	_ = query.OrderByDesc("id").Limit(limit).Offset(offset).Get(&rows)

	return rows, total
}

// Find is one of the team's reminders.
func (r *ReminderService) Find(team *models.Team, id uint) (*models.Reminder, error) {
	var reminder models.Reminder
	if err := facades.Orm().Query().Where("id", id).Where("team_id", team.ID).FirstOrFail(&reminder); err != nil {
		return nil, ErrReminderNotFound
	}

	return &reminder, nil
}

// Create schedules a reminder within the team's limit (ErrAppLimitReached).
// Validate it first; an invalid form is refused here as well.
func (r *ReminderService) Create(team *models.Team, author *models.User, role string, input ReminderInput) (*models.Reminder, error) {
	plan, errs := r.plan(author, role, nil, input)
	if len(errs) > 0 {
		return nil, fmt.Errorf("invalid reminder: %v", errs)
	}
	limit := int64(AppLimit(team, AppReminders))
	reminder := models.Reminder{TeamID: team.ID, UserID: &author.ID}
	fillReminder(&reminder, plan)
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		if err := lockTeamRow(tx, team.ID); err != nil {
			return err
		}
		if countActiveReminders(tx, team.ID) >= limit {
			return ErrAppLimitReached
		}
		if err := tx.Create(&reminder); err != nil {
			return fmt.Errorf("create reminder: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &reminder, nil
}

// Save stores an edit and schedules the next occurrence from it; one that
// had stopped counts against the limit again (ErrAppLimitReached).
func (r *ReminderService) Save(team *models.Team, reminder *models.Reminder, editor *models.User, role string, input ReminderInput) error {
	plan, errs := r.plan(editor, role, reminder, input)
	if len(errs) > 0 {
		return fmt.Errorf("invalid reminder: %v", errs)
	}
	limit := int64(AppLimit(team, AppReminders))
	edited := *reminder
	fillReminder(&edited, plan)
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		if err := lockTeamRow(tx, team.ID); err != nil {
			return err
		}
		stopped, err := tx.Model(&models.Reminder{}).Where("id", reminder.ID).WhereNull("next_run_at").Exists()
		if err != nil {
			return fmt.Errorf("reminder %d state: %w", reminder.ID, err)
		}
		if stopped && edited.NextRunAt != nil && countActiveReminders(tx, team.ID) >= limit {
			return ErrAppLimitReached
		}
		// Only the form's columns, and never an insert: Delete takes no lock.
		result, err := tx.Table("reminders").Where("id", reminder.ID).Update(map[string]any{
			"title": edited.Title, "note": edited.Note, "audience": edited.Audience, "frequency": edited.Frequency,
			"timezone": edited.Timezone, "starts_at": edited.StartsAt, "next_run_at": edited.NextRunAt,
			"updated_at": carbon.NewDateTime(carbon.Now()),
		})
		if err != nil {
			return fmt.Errorf("save reminder %d: %w", reminder.ID, err)
		}
		if result.RowsAffected == 0 && !rowExists(tx, "reminders", reminder.ID) {
			return ErrReminderNotFound
		}
		return nil
	})
	if err != nil {
		return err
	}
	*reminder = edited

	return nil
}

func fillReminder(reminder *models.Reminder, plan reminderPlan) {
	reminder.Title = strings.TrimSpace(plan.Title)
	reminder.Note = nil
	if note := strings.TrimSpace(plan.Note); note != "" {
		reminder.Note = &note
	}
	reminder.Audience, reminder.Frequency = plan.Audience, plan.Frequency
	reminder.Timezone = plan.zone.String()
	reminder.StartsAt = carbon.NewDateTime(carbon.New(plan.startsAt))
	reminder.NextRunAt = nil
	if next := NextReminderRun(plan.startsAt, reminder.Timezone, plan.Frequency, carbon.Now().StdTime()); next != nil {
		reminder.NextRunAt = carbon.NewDateTime(carbon.New(*next))
	}
}

// Delete removes a reminder.
func (r *ReminderService) Delete(reminder *models.Reminder) error {
	if _, err := facades.Orm().Query().Delete(reminder); err != nil {
		return fmt.Errorf("delete reminder %d: %w", reminder.ID, err)
	}

	return nil
}

// CanManageReminder: the author and the team's managers.
func CanManageReminder(reminder *models.Reminder, userID uint, role string) bool {
	return ManagesApps(role) || (CanWriteApps(role) && reminder.UserID != nil && *reminder.UserID == userID)
}

// stopPersonalReminders stops a departing member's own reminders in the
// team; the ones for the whole team go on.
func stopPersonalReminders(tx orm.Query, teamID, userID uint) error {
	if _, err := tx.Table("reminders").Where("team_id", teamID).Where("user_id", userID).Where("audience", AudienceMe).
		Update("next_run_at", nil); err != nil {
		return fmt.Errorf("stop reminders: %w", err)
	}

	return nil
}

// NextReminderRun is the first occurrence after `after`, or nil when a
// one-off reminder is past. Repeats count from startsAt on the wall clock
// of zone, so a monthly one on the 31st comes back on the 31st after a
// short month, and occurrences missed while nothing ran are skipped rather
// than sent in a burst.
func NextReminderRun(startsAt time.Time, zone, frequency string, after time.Time) *time.Time {
	if startsAt.After(after) {
		return &startsAt
	}
	if frequency != "daily" && frequency != "weekly" && frequency != "monthly" {
		return nil
	}
	loc, ok := support.LoadZone(zone)
	if !ok {
		loc = time.UTC
	}
	start, until := startsAt.In(loc), after.In(loc)
	// An estimate one step short; the loop walks the rest.
	var steps int
	switch frequency {
	case "daily":
		steps = int(until.Sub(start).Hours()/24) - 1
	case "weekly":
		steps = int(until.Sub(start).Hours()/(24*7)) - 1
	default:
		steps = (until.Year()-start.Year())*12 + int(until.Month()-start.Month()) - 1
	}
	for steps = max(steps, 0); ; steps++ {
		candidate := reminderStep(start, frequency, steps)
		if candidate.After(after) {
			return &candidate
		}
	}
}

// reminderStep is the occurrence `steps` repeats after start, on start's
// wall clock; a monthly one keeps its day, or the month's last day.
func reminderStep(start time.Time, frequency string, steps int) time.Time {
	year, month, day := start.Date()
	hour, minute, second := start.Clock()
	switch frequency {
	case "daily":
		day += steps
	case "weekly":
		day += 7 * steps
	default:
		month += time.Month(steps)
		last := time.Date(year, month+1, 0, 0, 0, 0, 0, start.Location()).Day()
		day = min(day, last)
	}

	return time.Date(year, month, day, hour, minute, second, 0, start.Location())
}

// SendDue claims the due reminders and queues their deliveries. It answers
// how many reminders went out.
func (r *ReminderService) SendDue() (int, error) {
	now := carbon.Now().StdTime().UTC().Truncate(time.Second)
	stamp := carbon.NewDateTime(carbon.New(now))
	var due []models.Reminder
	if err := facades.Orm().Query().Where("next_run_at <= ?", stamp).
		OrderBy("next_run_at").OrderBy("id").Limit(reminderBatch).Get(&due); err != nil {
		return 0, fmt.Errorf("due reminders: %w", err)
	}

	sent := 0
	var failed error
	for i := range due {
		reminder := &due[i]
		if reminder.NextRunAt == nil || reminder.StartsAt == nil {
			continue
		}
		var next *carbon.DateTime
		if at := NextReminderRun(reminder.StartsAt.StdTime(), reminder.Timezone, reminder.Frequency, now); at != nil {
			next = carbon.NewDateTime(carbon.New(*at))
		}
		// Read before the claim: once claimed, this occurrence is not retried.
		recipients, err := reminderRecipients(reminder)
		if err != nil {
			return sent, errors.Join(failed, err)
		}
		// The next occurrence is always after now, so a run that took the
		// reminder first leaves nothing due for this one to claim.
		claimed, err := facades.Orm().Query().Table("reminders").Where("id", reminder.ID).Where("next_run_at <= ?", stamp).
			Update(map[string]any{"next_run_at": next, "last_sent_at": stamp})
		if err != nil {
			return sent, errors.Join(failed, fmt.Errorf("claim reminder %d: %w", reminder.ID, err))
		}
		team := teamByID(reminder.TeamID)
		// Switched off meanwhile: the occurrence passes unsent.
		if claimed.RowsAffected == 0 || team == nil || !AppEnabled(nil, team, AppReminders) {
			continue
		}
		for _, userID := range recipients {
			if err := facades.Queue().Job(&jobs.DeliverReminder{}, []queue.Arg{
				{Type: "uint", Value: reminder.ID},
				{Type: "uint", Value: userID},
			}).OnConnection(facades.Config().GetString("queue.default", "sync")).Dispatch(); err != nil {
				// The others still get theirs.
				failed = errors.Join(failed, fmt.Errorf("queue reminder %d for user %d: %w", reminder.ID, userID, err))
			}
		}
		sent++
	}

	return sent, failed
}

// reminderRecipients: the author while still in the team, or every member.
func reminderRecipients(reminder *models.Reminder) ([]uint, error) {
	members := facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", reminder.TeamID)
	if reminder.Audience == AudienceMe {
		if reminder.UserID == nil {
			return nil, nil
		}
		members = members.Where("user_id", *reminder.UserID)
	}
	var ids []uint
	if err := members.OrderBy("user_id").Pluck("user_id", &ids); err != nil {
		return nil, fmt.Errorf("reminder %d recipients: %w", reminder.ID, err)
	}

	return ids, nil
}

func deliverReminder(reminderID, userID uint) error {
	var reminder models.Reminder
	if err := facades.Orm().Query().Where("id", reminderID).First(&reminder); err != nil {
		return fmt.Errorf("reminder %d: %w", reminderID, err)
	}
	// Deleted since it was claimed: nothing to say.
	if reminder.ID == 0 {
		return nil
	}
	team, user := teamByID(reminder.TeamID), userByID(userID)
	if team == nil || user == nil || user.SuspendedAt != nil {
		return nil
	}
	url := fmt.Sprintf("/teams/%d/reminders", team.ID)
	notify(user, "apps.reminder", map[string]string{"title": reminder.Title, "team": team.Name}, map[string]any{"url": url})
	note := ""
	if reminder.Note != nil {
		note = *reminder.Note
	}

	return NewMailService().Send("apps.reminder", user.Locale, user.Email, map[string]string{
		"team": team.Name, "title": reminder.Title, "note": note, "link": absoluteURL(url),
	})
}
