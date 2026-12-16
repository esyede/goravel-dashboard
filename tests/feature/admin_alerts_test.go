package feature

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	contractsqueue "github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/jobs"
	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AdminAlertsTestSuite struct {
	tests.FeatureSuite
	alerts *services.AdminAlertService
}

func TestAdminAlertsTestSuite(t *testing.T) {
	suite.Run(t, new(AdminAlertsTestSuite))
}

func (s *AdminAlertsTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.alerts = services.NewAdminAlertService()
	_ = os.RemoveAll("storage/mail")
	previous := facades.Config().GetString("mail.driver")
	facades.Config().Add("mail.driver", "dev")
	s.T().Cleanup(func() {
		facades.Config().Add("mail.driver", previous)
		carbon.ClearTestNow()
		_ = os.RemoveAll("storage/mail")
	})
}

// mails are the stored dev mails: "to subject" file names and bodies.
func (s *AdminAlertsTestSuite) mails() []string {
	files, _ := filepath.Glob("storage/mail/*.html")
	var mails []string
	for _, file := range files {
		body, err := os.ReadFile(file)
		s.Require().Nil(err)
		mails = append(mails, filepath.Base(file)+"\n"+string(body))
	}

	return mails
}

func (s *AdminAlertsTestSuite) fail(uuid string) {
	_, err := facades.DB().Table("failed_jobs").Insert(map[string]any{
		"uuid": uuid, "connection": "database", "queue": "default", "payload": `{"signature":"send_mail"}`,
		"exception": "SMTP refused", "failed_at": carbon.NewDateTime(carbon.Now()),
	})
	s.Require().Nil(err)
}

func (s *AdminAlertsTestSuite) refused(outcome string) {
	s.Require().Nil(facades.Orm().Query().Create(&models.PaymentEvent{Gateway: "tripay", Source: "callback", Outcome: outcome}))
}

func (s *AdminAlertsTestSuite) TestAdminsHearAboutFailuresOncePerCooldown() {
	s.Admin("Root", "admin@saas.test")
	gone := s.Admin("Gone", "gone@saas.test")
	_, err := facades.Orm().Query().Model(&models.Admin{}).Where("id", gone.ID).Update("suspended_at", carbon.NewDateTime(carbon.Now()))
	s.Require().Nil(err)
	s.fail("0199f3c2-5b8d-7f3e-9a16-2d4b8e0c7f01")
	s.fail("0199f3c2-5b8d-7f3e-9a16-2d4b8e0c7f02")
	s.refused(services.PaymentOutcomeSignature)
	s.refused("paid")

	raised, err := s.alerts.Check()
	s.Nil(err)
	s.Equal([]string{services.AlertFailedJobs, services.AlertPayments}, raised)
	mails := s.mails()
	s.Len(mails, 2, "only the active admin, once per kind")
	joined := strings.Join(mails, "\n")
	s.Contains(joined, "admin-saas-test")
	s.NotContains(joined, "gone-saas-test")
	s.Contains(joined, "<strong>2</strong> job(s) failed")
	s.Contains(joined, "/admin/billing/invoices")

	admin := s.AdminLogin("admin@saas.test")
	page := s.Content(s.Get(admin, "/admin/dashboard"))
	s.Contains(page, `data-admin-alert="failed_jobs"`)
	s.Contains(page, "2 jobs failed for good.")
	s.Contains(page, `data-admin-alert="payments_refused"`)

	// Inside the cooldown more failures wait; after it they come counted.
	carbon.SetTestNow(carbon.Now().AddMinutes(1))
	s.fail("0199f3c2-5b8d-7f3e-9a16-2d4b8e0c7f03")
	raised, err = s.alerts.Check()
	s.Nil(err)
	s.Empty(raised)
	carbon.SetTestNow(carbon.Now().AddMinutes(60))
	raised, err = s.alerts.Check()
	s.Nil(err)
	s.Equal([]string{services.AlertFailedJobs}, raised)
	s.Contains(strings.Join(s.mails(), "\n"), "<strong>1</strong> job(s) failed")

	carbon.SetTestNow(carbon.Now().AddDays(2))
	s.NotContains(s.Content(s.Get(admin, "/admin/dashboard")), "data-admin-alert=")
}

func (s *AdminAlertsTestSuite) TestAQueueNobodyWorksIsReported() {
	// Whole seconds, as every database stores them.
	carbon.SetTestNow(carbon.Now().StartOfSecond())
	queued := s.QueueMails()
	s.Admin("Root", "admin@saas.test")
	raised, err := s.alerts.Check()
	s.Nil(err)
	s.Empty(raised)
	var beat models.QueueHeartbeat
	s.Require().Nil(facades.Orm().Query().First(&beat))
	s.Equal("database", beat.Connection)
	s.Len(queued(), 1, "the test job waits on the queue")
	s.Contains(queued()[0], `"signature":"queue_heartbeat"`)

	carbon.SetTestNow(carbon.Now().AddMinutes(10))
	raised, err = s.alerts.Check()
	s.Nil(err)
	s.Empty(raised, "not late yet")
	carbon.SetTestNow(carbon.Now().AddMinutes(10))
	raised, err = s.alerts.Check()
	s.Nil(err)
	s.Equal([]string{services.AlertQueueStuck}, raised)
	s.Contains(strings.Join(s.mails(), "\n"), "<strong>20 minutes</strong>")
	// The test job may be lost: a new one goes out with the alert.
	s.Len(queued(), 2, "sent again")

	// A worker runs it: the next check sends a fresh one and stays quiet.
	s.Nil(facades.Queue().Job(&jobs.QueueHeartbeat{}, []contractsqueue.Arg{{Type: "uint", Value: beat.ID}}).DispatchSync())
	carbon.SetTestNow(carbon.Now().AddHours(2))
	raised, err = s.alerts.Check()
	s.Nil(err)
	s.Empty(raised)
	var fresh models.QueueHeartbeat
	s.Require().Nil(facades.Orm().Query().Where("id", beat.ID).First(&fresh))
	s.Nil(fresh.SeenAt)
	s.True(fresh.SentAt.Gt(beat.SentAt.Carbon))
}

func (s *AdminAlertsTestSuite) TestAlertsStayQuietWhenSwitchedOff() {
	s.Admin("Root", "admin@saas.test")
	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(services.FeatureAlerts): "false"}))
	s.fail("0199f3c2-5b8d-7f3e-9a16-2d4b8e0c7f09")
	raised, err := s.alerts.Check()
	s.Nil(err)
	s.Empty(raised)
	s.Empty(s.mails())
}

func (s *AdminAlertsTestSuite) TestMissingCompleteBackupAlertsOperators() {
	s.Admin("Root", "admin@saas.test")
	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(services.FeatureBackup): "true"}))
	raised, err := s.alerts.Check()
	s.Require().NoError(err)
	s.Contains(raised, services.AlertBackup)
	s.Contains(strings.Join(s.mails(), "\n"), "Backup needs attention")
}
