package feature

import (
	"testing"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

// Writes from a request change only their own columns: an account loaded
// at the start of a request must not write back state changed meanwhile.
type StaleWritesTestSuite struct {
	tests.FeatureSuite
}

func TestStaleWritesTestSuite(t *testing.T) {
	suite.Run(t, new(StaleWritesTestSuite))
}

func (s *StaleWritesTestSuite) SetupTest() {
	s.TruncateAllTables()
}

func (s *StaleWritesTestSuite) suspendBehind(user *models.User) {
	_, err := facades.Orm().Query().Table("users").Where("id", user.ID).Update("suspended_at", carbon.NewDateTime(carbon.Now()))
	s.Nil(err)
}

func (s *StaleWritesTestSuite) suspended(id uint) bool {
	var fresh models.User
	s.Require().Nil(facades.Orm().Query().Where("id", id).First(&fresh))
	return fresh.SuspendedAt != nil
}

// A suspension made while a 2FA setup or a profile edit was in flight stays.
func (s *StaleWritesTestSuite) TestSuspensionSurvivesStaleWrites() {
	user := s.User("Ayu", "ayu@example.com") // the copy a request loaded
	s.suspendBehind(user)

	_, _, err := services.NewTwoFactorService().Setup(user, user.Email)
	s.Nil(err)
	s.True(s.suspended(user.ID), "2FA setup")

	s.Nil(services.NewUserService().Update(user, "Ayu Renamed", user.Email, "id"))
	s.True(s.suspended(user.ID), "admin edit")
	var fresh models.User
	s.Nil(facades.Orm().Query().Where("id", user.ID).First(&fresh))
	s.Equal("Ayu Renamed", fresh.Name)
	s.Equal("id", fresh.Locale)
	s.NotEmpty(fresh.TOTPSecret, "the 2FA setup is kept too")
}

// An edit writes the form's columns only, and never brings a deleted row back.
func (s *StaleWritesTestSuite) TestAppEditsKeepOtherChangesAndDeletions() {
	user := s.User("Ayu", "ayu@example.com")
	team, err := services.NewTeamService().CreateTeam(user, "Alpha")
	s.Require().Nil(err)
	stamp := carbon.NewDateTime(carbon.Now())
	touch := func(table string, id uint, column string) {
		_, err := facades.Orm().Query().Table(table).Where("id", id).Update(column, stamp)
		s.Nil(err)
	}
	has := func(table string, id uint, column string) bool {
		found, err := facades.Orm().Query().Table(table).Where("id", id).WhereNotNull(column).Exists()
		s.Nil(err)
		return found
	}

	tasks := services.NewTaskService()
	taskInput := services.TaskInput{Title: "Ship", Priority: "normal"}
	task, err := tasks.Create(team, user, taskInput)
	s.Require().Nil(err)
	touch("tasks", task.ID, "completed_at")
	taskInput.Title = "Ship it"
	s.Nil(tasks.Save(team, task, user, taskInput))
	s.True(has("tasks", task.ID, "completed_at"))
	s.Nil(tasks.Delete(task))
	s.ErrorIs(tasks.Save(team, task, user, taskInput), services.ErrTaskNotFound)
	s.False(has("tasks", task.ID, "id"))

	notes := services.NewNoteService()
	note, err := notes.Create(team, user, services.NoteInput{Title: "Plan", Body: "x"})
	s.Require().Nil(err)
	s.Nil(notes.Save(note, user, services.NoteInput{Title: "Plan B", Body: "y"}))
	s.Nil(notes.Delete(note))
	s.ErrorIs(notes.Save(note, user, services.NoteInput{Title: "Plan C", Body: "z"}), services.ErrNoteNotFound)
	s.False(has("notes", note.ID, "id"))

	reminders := services.NewReminderService()
	input := services.ReminderInput{Title: "Pay", Audience: services.AudienceMe, Frequency: "monthly", StartsAt: "2030-01-31T09:00"}
	reminder, err := reminders.Create(team, user, services.RoleOwner, input)
	s.Require().Nil(err)
	touch("reminders", reminder.ID, "last_sent_at")
	s.Nil(reminders.Save(team, reminder, user, services.RoleOwner, input))
	s.True(has("reminders", reminder.ID, "last_sent_at"))
	s.Nil(reminders.Delete(reminder))
	s.ErrorIs(reminders.Save(team, reminder, user, services.RoleOwner, input), services.ErrReminderNotFound)
	s.False(has("reminders", reminder.ID, "id"))
}

// A banner or article read just before an admin write is not served after it.
func (s *StaleWritesTestSuite) TestContentVersionChangesOnWrite() {
	news := services.NewNewsService()
	s.Empty(news.Latest(3))
	now := carbon.NewDateTime(carbon.Now().SubMinute())
	s.Nil(facades.Orm().Query().Create(&models.News{Title: "Hello", Body: "x", Format: services.NewsFormatText, PublishedAt: now}))
	s.Empty(news.Latest(3), "still cached")
	services.ForgetContentCache()
	s.Len(news.Latest(3), 1)

	// A reader that loaded before the write stores its copy after it.
	old := "content.news.latest." + facades.Cache().GetString("content.version")
	services.ForgetContentCache()
	s.Nil(facades.Cache().Put(old, `{"Rows":[]}`, time.Minute))
	s.Len(news.Latest(3), 1)

	// A failed read is not cached as "no news".
	services.ForgetContentCache()
	s.WithoutTable("news", func() { s.Empty(news.Latest(3)) })
	s.Len(news.Latest(3), 1)
}

// Settings that cannot be read keep their last values: the defaults would
// end maintenance.
func (s *StaleWritesTestSuite) TestUnreadableSettingsKeepTheirLastValues() {
	settings := services.NewSettingsService()
	s.Empty(settings.Update(map[string]string{"app.maintenance": "true"}))
	s.True(settings.Bool(nil, "app.maintenance"))
	services.ForgetSettingsCache()
	s.WithoutTable("settings", func() { s.True(settings.Bool(nil, "app.maintenance")) })
	s.True(settings.Bool(nil, "app.maintenance"))
}
