package feature

import (
	"errors"
	"os"
	"testing"

	contractsqueue "github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/jobs"
	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AdminMailLogsTestSuite struct {
	tests.FeatureSuite
}

func TestAdminMailLogsTestSuite(t *testing.T) {
	suite.Run(t, new(AdminMailLogsTestSuite))
}

func (s *AdminMailLogsTestSuite) SetupTest() {
	s.TruncateAllTables()
	previous := facades.Config().GetString("mail.driver")
	facades.Config().Add("mail.driver", "dev")
	s.T().Cleanup(func() {
		facades.Config().Add("mail.driver", previous)
		_ = os.RemoveAll("storage/mail")
	})
}

func (s *AdminMailLogsTestSuite) logs() []models.MailLog {
	var rows []models.MailLog
	s.Require().Nil(facades.Orm().Query().OrderBy("id").Find(&rows))

	return rows
}

func (s *AdminMailLogsTestSuite) TestEachMailIsLoggedAndMovedOnByItsDelivery() {
	queued := s.QueueMails()
	s.Nil(services.NewMailSuppressionService().Add("gone@example.com", "550 5.1.1 User unknown"))
	mail := services.NewMailService()
	s.Nil(mail.Send("account.deleted", "en", "Taylor@Example.com", nil))
	s.Nil(mail.Send("account.deleted", "en", "gone@example.com", nil))

	rows := s.logs()
	s.Require().Len(rows, 2)
	s.Equal("taylor@example.com", rows[0].Recipient)
	s.Equal(services.MailStatusQueued, rows[0].Status)
	s.Equal("account.deleted", rows[0].Template)
	s.NotEmpty(rows[0].Subject)
	s.Equal(services.MailStatusSuppressed, rows[1].Status)
	s.Len(queued(), 1)

	// The worker delivers it (the dev driver stores it).
	s.Nil(facades.Queue().Job(&jobs.SendMail{}, []contractsqueue.Arg{
		{Type: "string", Value: "taylor@example.com"}, {Type: "string", Value: "Hi"},
		{Type: "string", Value: "<p>Hi</p>"}, {Type: "uint", Value: rows[0].ID},
	}).DispatchSync())
	rows = s.logs()
	s.Equal(services.MailStatusSent, rows[0].Status)
	s.Equal(uint(1), rows[0].Attempts)
	s.NotNil(rows[0].SentAt)

	// A mail queued before the log (three arguments) still goes out.
	s.Nil(facades.Queue().Job(&jobs.SendMail{}, []contractsqueue.Arg{
		{Type: "string", Value: "old@example.com"}, {Type: "string", Value: "Hi"}, {Type: "string", Value: "<p>Hi</p>"},
	}).DispatchSync())
	s.Len(s.logs(), 2)

	refused := services.OpenMailLog("mail.test", "ghost@example.com", "Hello", services.MailStatusQueued)
	services.RecordDelivery(refused, &jobs.RecipientRejectedError{To: "ghost@example.com", Reason: "550 5.1.1 User unknown"}, false)
	failed := services.OpenMailLog("mail.test", "taylor@example.com", "Hello", services.MailStatusQueued)
	services.RecordDelivery(failed, errors.New("smtp: connection refused"), false)
	services.RecordDelivery(failed, errors.New("smtp: connection refused"), false)
	rows = s.logs()
	s.Equal(services.MailStatusRefused, rows[2].Status)
	s.Contains(*rows[2].Error, "550 5.1.1")
	s.Equal(services.MailStatusFailed, rows[3].Status)
	s.Equal(uint(2), rows[3].Attempts)
}

func (s *AdminMailLogsTestSuite) TestAdminsSearchTheMailLog() {
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")
	user := s.User("Taylor", "taylor@example.com")
	sent := services.OpenMailLog("auth.magic_link", "taylor@example.com", "Your sign-in link", services.MailStatusQueued)
	services.RecordDelivery(sent, nil, false)
	refused := services.OpenMailLog("invite.member", "jess@example.com", "You are invited", services.MailStatusQueued)
	services.RecordDelivery(refused, &jobs.RecipientRejectedError{To: "jess@example.com", Reason: "550 5.1.1 User unknown"}, false)

	page := s.Content(s.Get(admin, "/admin/mail-logs"))
	s.Contains(page, "taylor@example.com")
	s.Contains(page, "550 5.1.1 User unknown")
	s.Contains(page, `data-mail-status="refused"`)
	filtered := s.Content(s.Get(admin, "/admin/mail-logs?q=taylor"))
	s.Contains(filtered, "auth.magic_link")
	s.NotContains(filtered, "jess@example.com")
	byStatus := s.Content(s.Get(admin, "/admin/mail-logs?status=refused"))
	s.Contains(byStatus, "jess@example.com")
	s.NotContains(byStatus, "auth.magic_link")
	s.Contains(s.Content(s.Get(admin, "/admin/users/"+itoaID(user.ID))), "/admin/mail-logs?q=taylor%40example.com")
	s.Get(nil, "/admin/mail-logs").AssertFound()
}
