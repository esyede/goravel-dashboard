package feature

import (
	"fmt"
	nethttp "net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

// Applications: optional apps (Notes, Tasks, Reminders) the admin offers,
// a plan may withhold, and each team switches on for itself.
type ApplicationsTestSuite struct {
	tests.FeatureSuite
	team                   *models.Team
	owner, editor, viewer  *models.User
	ownerC, editorC, viewC *nethttp.Cookie
}

func TestApplicationsTestSuite(t *testing.T) {
	suite.Run(t, new(ApplicationsTestSuite))
}

func (s *ApplicationsTestSuite) SetupTest() {
	s.TruncateAllTables()
	services.ForgetSettingsCache()
	s.owner = s.User("Ayu", "owner@example.com")
	s.editor = s.User("Budi", "editor@example.com")
	s.viewer = s.User("Citra", "viewer@example.com")
	var err error
	s.team, err = services.NewTeamService().CreateTeam(s.owner, "Acme")
	s.Require().Nil(err)
	s.join(s.team, s.editor, services.RoleEditor)
	s.join(s.team, s.viewer, services.RoleViewer)
	s.ownerC = s.MemberLogin("owner@example.com")
	s.editorC = s.MemberLogin("editor@example.com")
	s.viewC = s.MemberLogin("viewer@example.com")
}

func (s *ApplicationsTestSuite) TearDownTest() {
	carbon.ClearTestNow()
	services.ResetEntitlementProviders()
}

func (s *ApplicationsTestSuite) join(team *models.Team, user *models.User, role string) {
	s.Require().Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: team.ID, UserID: user.ID, Role: role}))
}

func (s *ApplicationsTestSuite) switchOn(team *models.Team, owner *models.User, key string) {
	_, err := services.EnableApp(team, owner, key)
	s.Require().Nil(err)
}

func (s *ApplicationsTestSuite) set(key, value string) {
	s.Require().Empty(services.NewSettingsService().Update(map[string]string{key: value}))
}

func (s *ApplicationsTestSuite) url(path string) string {
	return fmt.Sprintf("/teams/%d%s", s.team.ID, path)
}

// send makes a request, with htmx's header when htmx is set.
func (s *ApplicationsTestSuite) send(cookie *nethttp.Cookie, method, uri string, form url.Values, htmx bool) {
	request := s.Http(s.T()).WithCookie(cookie).WithHeader("Content-Type", "application/x-www-form-urlencoded")
	if htmx {
		request = request.WithHeader("HX-Request", "true")
	}
	body := strings.NewReader(form.Encode())
	var err error
	switch method {
	case "POST":
		_, err = request.Post(uri, body)
	case "PATCH":
		_, err = request.Patch(uri, body)
	case "DELETE":
		_, err = request.Delete(uri, body)
	}
	s.Require().Nil(err)
}

// flashAfter makes a request and returns the next page's body, where the
// flash it left shows.
func (s *ApplicationsTestSuite) flashAfter(cookie *nethttp.Cookie, method, uri string, form url.Values) string {
	s.send(cookie, method, uri, form, false)

	return s.Content(s.Get(cookie, s.url("/dashboard")))
}

func (s *ApplicationsTestSuite) count(table string, where ...any) int64 {
	query := facades.Orm().Query().Table(table)
	for i := 0; i+1 < len(where); i += 2 {
		query = query.Where(where[i].(string), where[i+1])
	}
	n, err := query.Count()
	s.Require().Nil(err)

	return n
}

// ------------------------------------------------------------ catalog

func (s *ApplicationsTestSuite) TestManagersSwitchAppsOnForTheWholeTeam() {
	catalog, notes := s.url("/apps"), s.url("/notes")

	s.Get(s.editorC, notes).AssertNotFound()
	page := s.Content(s.Get(s.editorC, catalog))
	s.Contains(page, `data-app="notes" data-enabled="false"`)
	s.Contains(page, "Ask a team admin to switch it on.")
	s.Contains(s.flashAfter(s.editorC, "POST", catalog+"/notes", nil), flashed("team.forbidden"))

	res, err := s.Http(s.T()).WithCookie(s.ownerC).Post(catalog+"/notes", nil)
	s.Require().Nil(err)
	res.AssertStatus(nethttp.StatusSeeOther)
	res.AssertHeader("Location", notes)
	s.Contains(s.Content(s.Get(s.ownerC, notes)), flashed("apps.catalog.enabled"))
	s.Equal(int64(1), s.count("activity_logs", "action", "app.enabled", "team_id", s.team.ID))
	s.Contains(s.Content(s.Get(s.editorC, notes)), `href="`+notes+`"`)

	s.User("Dewi", "stranger@example.com")
	s.Get(s.MemberLogin("stranger@example.com"), notes).AssertStatus(nethttp.StatusForbidden)
	s.Contains(s.flashAfter(s.ownerC, "POST", catalog+"/nope", nil), flashed("apps.catalog.unavailable"))

	s.Require().Nil(facades.Orm().Query().Create(&models.Note{TeamID: s.team.ID, UserID: &s.owner.ID, Title: "Kept", Body: "<p>Still here</p>"}))
	s.Contains(s.flashAfter(s.ownerC, "DELETE", catalog+"/notes", nil), flashed("apps.catalog.disabled"))
	s.Get(s.ownerC, notes).AssertNotFound()
	s.send(s.ownerC, "POST", catalog+"/notes", nil, false)
	s.Contains(s.Content(s.Get(s.ownerC, notes)), "Kept")
}

func (s *ApplicationsTestSuite) TestTheAdminOffersAndWithdrawsAppsForEveryTeam() {
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")
	s.switchOn(s.team, s.owner, services.AppTasks)

	page := s.Content(s.Get(admin, "/admin/applications"))
	s.Contains(page, `id="application-tasks"`)
	s.Contains(page, "Used by 1 team")
	s.Contains(page, "One team uses this app.")
	s.NotContains(page, "[2,*]")
	s.Contains(page, `data-app-settings="reminders"`)

	res, err := s.Http(s.T()).WithCookie(admin).WithHeader("HX-Request", "true").
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch("/admin/applications/tasks", strings.NewReader("enabled=false"))
	s.Require().Nil(err)
	res.AssertOk()
	s.Contains(s.Content(res), "Withdrawn")
	s.Equal(int64(1), s.count("activity_logs", "action", "admin.application_toggled"))
	s.Get(s.ownerC, s.url("/tasks")).AssertNotFound()
	s.NotContains(s.Content(s.Get(s.ownerC, s.url("/apps"))), `data-app="tasks"`)

	s.PatchForm(admin, "/admin/applications/tasks", "enabled=true").AssertStatus(nethttp.StatusSeeOther)
	s.Get(s.ownerC, s.url("/tasks")).AssertOk()

	s.PatchForm(admin, "/admin/applications/reminders/settings", "limits__reminders=0").AssertStatus(422)
	s.PatchForm(admin, "/admin/applications/reminders/settings", "limits__reminders=3").AssertStatus(nethttp.StatusSeeOther)
	s.Equal(3, services.AppLimit(s.team, services.AppReminders))
	s.PatchForm(admin, "/admin/applications/nope", "enabled=true").AssertNotFound()
}

func (s *ApplicationsTestSuite) TestAPlanCanWithholdAnApp() {
	s.switchOn(s.team, s.owner, services.AppTasks)
	fake := &fakeEntitlements{
		limits: map[uint]map[string]int{s.team.ID: {services.LimitNotes: 1}},
		allows: map[uint]map[string]bool{s.team.ID: {services.AppCapability(services.AppTasks): false}},
	}
	services.SetEntitlementProviders(fake)

	s.Get(s.ownerC, s.url("/tasks")).AssertNotFound()
	s.Contains(s.Content(s.Get(s.ownerC, s.url("/apps"))), "Not in your plan")
	s.Contains(s.flashAfter(s.ownerC, "POST", s.url("/apps/tasks"), nil), flashed("apps.catalog.unavailable"))

	s.switchOn(s.team, s.owner, services.AppNotes)
	s.Contains(s.flashAfter(s.ownerC, "POST", s.url("/notes"), url.Values{"title": {"One"}}), flashed("apps.notes.created"))
	s.send(s.ownerC, "POST", s.url("/notes"), url.Values{"title": {"Two"}}, false)
	s.Equal(int64(1), s.count("notes"))
}

// -------------------------------------------------------------- notes

func (s *ApplicationsTestSuite) TestMembersWriteNotesAndOnlyAuthorsOrManagersDeleteThem() {
	s.switchOn(s.team, s.owner, services.AppNotes)
	notes := s.url("/notes")

	s.Get(s.viewC, notes+"/create").AssertStatus(nethttp.StatusForbidden)
	res, err := s.Http(s.T()).WithCookie(s.editorC).WithHeader("HX-Request", "true").
		WithHeader("Content-Type", "application/x-www-form-urlencoded").Post(notes, strings.NewReader("title=&body="))
	s.Require().Nil(err)
	res.AssertStatus(422)
	s.Contains(s.Content(res), "Give the note a title.")

	created := s.flashAfter(s.editorC, "POST", notes, url.Values{
		"title": {"Runbook"}, "body": {`<p>Restart <strong>nginx</strong></p><script>alert(1)</script>`},
	})
	s.Contains(created, flashed("apps.notes.created"))
	var note models.Note
	s.Require().Nil(facades.Orm().Query().Where("team_id", s.team.ID).First(&note))
	s.Equal("<p>Restart <strong>nginx</strong></p>", note.Body)
	shown := s.Content(s.Get(s.viewC, fmt.Sprintf("%s/%d", notes, note.ID)))
	s.Contains(shown, "<strong>nginx</strong>")
	s.NotContains(shown, "alert(1)")

	s.send(s.viewC, "POST", fmt.Sprintf("%s/%d/pin", notes, note.ID), nil, false)
	s.Require().Nil(facades.Orm().Query().Where("id", note.ID).First(&note))
	s.Nil(note.PinnedAt, "viewers cannot pin")
	s.Contains(s.flashAfter(s.ownerC, "POST", fmt.Sprintf("%s/%d/pin", notes, note.ID), nil), flashed("apps.notes.pinned"))
	s.Contains(s.Content(s.Get(s.viewC, notes)), "data-pinned-notes")
	s.Contains(s.Content(s.Get(s.viewC, notes+"?q=nginx")), "Runbook")
	s.Contains(s.Content(s.Get(s.viewC, notes+"?q=missing")), "No notes match your search.")

	s.Contains(s.flashAfter(s.ownerC, "PATCH", fmt.Sprintf("%s/%d", notes, note.ID), url.Values{"title": {"Runbook v2"}, "body": {"<p>Reload</p>"}}), flashed("apps.notes.saved"))
	s.Require().Nil(facades.Orm().Query().Where("id", note.ID).First(&note))
	s.Require().NotNil(note.UpdatedBy)
	s.Equal(s.owner.ID, *note.UpdatedBy)

	other := &models.Note{TeamID: s.team.ID, UserID: &s.owner.ID, Title: "Owner's"}
	s.Require().Nil(facades.Orm().Query().Create(other))
	s.send(s.editorC, "DELETE", fmt.Sprintf("%s/%d", notes, other.ID), nil, false)
	s.Equal(int64(1), s.count("notes", "id", other.ID), "an editor cannot delete someone else's note")
	s.Contains(s.flashAfter(s.editorC, "DELETE", fmt.Sprintf("%s/%d", notes, note.ID), nil), flashed("apps.notes.deleted"))
	s.Equal(int64(1), s.count("activity_logs", "action", "note.deleted", "team_id", s.team.ID))

	elsewhereOwner := s.User("Eka", "else@example.com")
	elsewhere, err := services.NewTeamService().CreateTeam(elsewhereOwner, "Else")
	s.Require().Nil(err)
	s.switchOn(elsewhere, elsewhereOwner, services.AppNotes)
	s.Get(s.MemberLogin("else@example.com"), fmt.Sprintf("/teams/%d/notes/%d", elsewhere.ID, other.ID)).AssertNotFound()
}

// -------------------------------------------------------------- tasks

func (s *ApplicationsTestSuite) TestTasksAreAssignedCompletedAndLimited() {
	s.switchOn(s.team, s.owner, services.AppTasks)
	s.set("limits.open_tasks", "2")
	tasks := s.url("/tasks")
	stranger := s.User("Dewi", "stranger@example.com")

	res, err := s.Http(s.T()).WithCookie(s.ownerC).WithHeader("HX-Request", "true").
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(tasks, strings.NewReader(fmt.Sprintf("title=Ship+it&assignee_id=%d", stranger.ID)))
	s.Require().Nil(err)
	res.AssertStatus(422)
	s.Contains(s.Content(res), "has-error")
	s.send(s.viewC, "POST", tasks, url.Values{"title": {"Nope"}}, false)
	s.Equal(int64(0), s.count("tasks"))

	created := s.flashAfter(s.ownerC, "POST", tasks, url.Values{
		"title": {"Ship it"}, "assignee_id": {fmt.Sprint(s.editor.ID)}, "priority": {"high"}, "due_on": {"2030-01-15"},
	})
	s.Contains(created, flashed("apps.tasks.created"))
	s.Equal(int64(1), s.count("notifications", "user_id", s.editor.ID, "type", "apps.task_assigned"))
	var task models.Task
	s.Require().Nil(facades.Orm().Query().Where("team_id", s.team.ID).First(&task))
	s.Equal("high", task.Priority)

	s.Contains(s.Content(s.Get(s.editorC, tasks+"?assignee=me")), "Ship it")
	s.Contains(s.Content(s.Get(s.ownerC, tasks+"?assignee=me")), "No tasks match these filters.")

	s.send(s.editorC, "POST", tasks, url.Values{"title": {"Second"}}, false)
	s.send(s.editorC, "POST", tasks, url.Values{"title": {"Third"}}, false)
	s.Equal(int64(2), s.count("tasks"))

	s.Contains(s.flashAfter(s.editorC, "POST", fmt.Sprintf("%s/%d/completion", tasks, task.ID), nil), flashed("apps.tasks.completed"))
	s.Require().Nil(facades.Orm().Query().Where("id", task.ID).First(&task))
	s.NotNil(task.CompletedAt)
	s.send(s.editorC, "POST", tasks, url.Values{"title": {"Third"}}, false)
	reopened := s.flashAfter(s.editorC, "DELETE", fmt.Sprintf("%s/%d/completion", tasks, task.ID), nil)
	s.Contains(reopened, "Your team has reached its limit of 2 open tasks.")

	var third models.Task
	s.Require().Nil(facades.Orm().Query().Where("title", "Third").First(&third))
	s.send(s.editorC, "DELETE", fmt.Sprintf("%s/%d", tasks, task.ID), nil, false)
	s.Equal(int64(1), s.count("tasks", "id", task.ID), "an editor cannot delete someone else's task")
	s.Contains(s.flashAfter(s.editorC, "DELETE", fmt.Sprintf("%s/%d", tasks, third.ID), nil), flashed("apps.tasks.deleted"))

	s.Require().Nil(services.NewTeamService().RemoveMember(s.owner, s.team, s.editor))
	s.Require().Nil(facades.Orm().Query().Where("id", task.ID).First(&task))
	s.Nil(task.AssigneeID)
}

func (s *ApplicationsTestSuite) TestAssigneesHearOnceWhenATaskFallsDue() {
	s.switchOn(s.team, s.owner, services.AppTasks)
	due := carbon.Now().AddDay().ToDateString()
	task := &models.Task{TeamID: s.team.ID, Title: "Renew domain", Priority: "normal", AssigneeID: &s.editor.ID, CreatedBy: &s.owner.ID, DueOn: &due}
	s.Require().Nil(facades.Orm().Query().Create(task))
	tasks := services.NewTaskService()

	n, err := tasks.NotifyDue()
	s.Nil(err)
	s.Equal(0, n)
	carbon.SetTestNow(carbon.Now().AddDay())
	n, err = tasks.NotifyDue()
	s.Nil(err)
	s.Equal(1, n)
	n, _ = tasks.NotifyDue()
	s.Equal(0, n)
	s.Equal(int64(1), s.count("notifications", "user_id", s.editor.ID, "type", "apps.task_due"))
	s.Require().Nil(facades.Orm().Query().Where("id", task.ID).First(task))
	s.NotNil(task.DueNotifiedAt)
}

// ---------------------------------------------------------- reminders

func (s *ApplicationsTestSuite) TestRemindersGoOutOnTimeAndRepeat() {
	s.switchOn(s.team, s.owner, services.AppReminders)
	page := s.url("/reminders")
	at := carbon.Now().AddHours(2).StdTime().UTC().Format(services.ReminderTimeLayout)

	s.send(s.editorC, "POST", page, url.Values{"title": {"Standup"}, "audience": {"team"}, "starts_at": {at}}, false)
	s.send(s.editorC, "POST", page, url.Values{"title": {"Late"}, "starts_at": {"2001-01-01T09:00"}}, false)
	s.Equal(int64(0), s.count("reminders"), "editors cannot remind the team; the past is refused")

	created := s.flashAfter(s.ownerC, "POST", page, url.Values{
		"title": {"Standup"}, "note": {"Bring blockers"}, "audience": {"team"}, "frequency": {"daily"}, "starts_at": {at},
	})
	s.Contains(created, flashed("apps.reminders.created"))
	var reminder models.Reminder
	s.Require().Nil(facades.Orm().Query().Where("team_id", s.team.ID).First(&reminder))

	reminders := services.NewReminderService()
	n, err := reminders.SendDue()
	s.Nil(err)
	s.Equal(0, n)
	carbon.SetTestNow(carbon.Now().AddHours(3))
	n, err = reminders.SendDue()
	s.Nil(err)
	s.Equal(1, n)
	n, _ = reminders.SendDue()
	s.Equal(0, n)
	for _, member := range []*models.User{s.owner, s.editor, s.viewer} {
		s.Equal(int64(1), s.count("notifications", "user_id", member.ID, "type", "apps.reminder"))
	}
	s.Equal(int64(3), s.count("mail_logs", "template", "apps.reminder"))
	s.Equal(int64(1), s.count("mail_logs", "recipient", "viewer@example.com", "subject", "Reminder: Standup"))

	var sent models.Reminder
	s.Require().Nil(facades.Orm().Query().Where("id", reminder.ID).First(&sent))
	s.Require().NotNil(sent.NextRunAt)
	next := sent.NextRunAt.StdTime()
	s.Equal(reminder.StartsAt.StdTime().Add(24*time.Hour), next)

	// Switched off: the occurrence passes unsent and the schedule moves on.
	s.send(s.ownerC, "DELETE", s.url("/apps/reminders"), nil, false)
	carbon.SetTestNow(carbon.Now().AddDay())
	n, _ = reminders.SendDue()
	s.Equal(0, n)
	s.Equal(int64(3), s.count("mail_logs", "template", "apps.reminder"))
	s.Require().Nil(facades.Orm().Query().Where("id", reminder.ID).First(&sent))
	s.True(sent.NextRunAt.StdTime().After(next))
}

func (s *ApplicationsTestSuite) TestAOneOffReminderStopsAndCountsAgainstTheLimitUntilThen() {
	s.switchOn(s.team, s.owner, services.AppReminders)
	s.set("limits.reminders", "1")
	page := s.url("/reminders")
	at := carbon.Now().AddHour().StdTime().UTC().Format(services.ReminderTimeLayout)

	s.Contains(s.flashAfter(s.editorC, "POST", page, url.Values{"title": {"Call the bank"}, "starts_at": {at}}), flashed("apps.reminders.created"))
	s.Contains(s.flashAfter(s.editorC, "POST", page, url.Values{"title": {"Second"}, "starts_at": {at}}), "Your team has reached its limit of 1 scheduled reminders.")

	carbon.SetTestNow(carbon.Now().AddHours(2))
	n, err := services.NewReminderService().SendDue()
	s.Nil(err)
	s.Equal(1, n)
	var sent models.Reminder
	s.Require().Nil(facades.Orm().Query().Where("team_id", s.team.ID).First(&sent))
	s.Nil(sent.NextRunAt)
	s.Equal(int64(1), s.count("notifications", "user_id", s.editor.ID, "type", "apps.reminder"))
	s.Equal(int64(0), s.count("notifications", "user_id", s.owner.ID, "type", "apps.reminder"))
	s.Contains(s.Content(s.Get(s.editorC, page+"?status=stopped")), "Call the bank")

	s.Contains(s.flashAfter(s.ownerC, "DELETE", fmt.Sprintf("%s/%d", page, sent.ID), nil), flashed("apps.reminders.deleted"))
}

func (s *ApplicationsTestSuite) TestAMemberWhoLeavesStopsTheirOwnReminders() {
	s.switchOn(s.team, s.owner, services.AppReminders)
	at := carbon.NewDateTime(carbon.Now().AddDay())
	mine := &models.Reminder{
		TeamID: s.team.ID, UserID: &s.editor.ID, Title: "Mine", Audience: services.AudienceMe, Frequency: services.ReminderOnce,
		Timezone: "UTC", StartsAt: at, NextRunAt: at,
	}
	s.Require().Nil(facades.Orm().Query().Create(mine))
	s.Require().Nil(services.NewTeamService().LeaveTeam(s.editor, s.team))
	s.Equal(int64(1), s.count("reminders", "id", mine.ID, "next_run_at", nil))
	s.Get(s.editorC, s.url("/reminders")).AssertStatus(nethttp.StatusForbidden)
}

// The edit form shows the start, not the next run: saving it unchanged in
// February must not move a reminder off the 31st.
func (s *ApplicationsTestSuite) TestEditingAMonthlyReminderKeepsItsDay() {
	s.switchOn(s.team, s.owner, services.AppReminders)
	reminder, err := services.NewReminderService().Create(s.team, s.owner, services.RoleOwner, services.ReminderInput{
		Title: "Rent", Audience: services.AudienceMe, Frequency: "monthly", StartsAt: "2001-01-31T09:00",
	})
	s.Require().Nil(err)
	s.Contains(s.Content(s.Get(s.ownerC, s.url(fmt.Sprintf("/reminders/%d/edit", reminder.ID)))), `value="2001-01-31T09:00"`)
}

// Recipients that cannot be read leave the reminder due; one that cannot be
// queued does not keep the others from being tried.
func (s *ApplicationsTestSuite) TestReminderFailuresAreRetriedOrReported() {
	s.switchOn(s.team, s.owner, services.AppReminders)
	at := carbon.NewDateTime(carbon.Now().SubMinute())
	reminder := &models.Reminder{
		TeamID: s.team.ID, UserID: &s.owner.ID, Title: "Standup", Audience: "team", Frequency: services.ReminderOnce,
		Timezone: "UTC", StartsAt: at, NextRunAt: at,
	}
	s.Require().Nil(facades.Orm().Query().Create(reminder))
	reminders := services.NewReminderService()

	s.WithoutTable("team_user", func() {
		_, err := reminders.SendDue()
		s.NotNil(err)
	})
	s.Equal(int64(0), s.count("reminders", "id", reminder.ID, "next_run_at", nil), "still due")

	s.QueueMails()
	s.WithoutTable("jobs", func() {
		_, err := reminders.SendDue()
		s.Require().NotNil(err)
		for _, user := range []*models.User{s.owner, s.editor, s.viewer} {
			s.Contains(err.Error(), fmt.Sprintf("for user %d:", user.ID))
		}
	})
}
