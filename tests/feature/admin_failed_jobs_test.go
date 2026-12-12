package feature

import (
	"strings"
	"testing"

	contractsqueue "github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/jobs"
	"goravel/app/models"
	"goravel/tests"
)

type AdminFailedJobsTestSuite struct {
	tests.FeatureSuite
}

func TestAdminFailedJobsTestSuite(t *testing.T) {
	suite.Run(t, new(AdminFailedJobsTestSuite))
}

func (s *AdminFailedJobsTestSuite) SetupTest() {
	s.TruncateAllTables()
}

// fail queues a real job, then moves it to failed_jobs as the worker would,
// so the payload has the framework's own format.
func (s *AdminFailedJobsTestSuite) fail(uuid, connection, exception string) uint {
	s.Require().Nil(facades.Queue().Job(&jobs.SendMail{}, []contractsqueue.Arg{{Type: "string", Value: "taylor@example.com"}, {Type: "string", Value: "Hi"}, {Type: "string", Value: uuid}}).OnConnection("database").Dispatch())
	var payloads []string
	s.Require().Nil(facades.DB().Table("jobs").OrderBy("id").Pluck("payload", &payloads))
	s.Require().Len(payloads, 1)
	_, err := facades.DB().Table("jobs").Where("id > ?", 0).Delete()
	s.Require().Nil(err)
	_, err = facades.DB().Table("failed_jobs").Insert(map[string]any{
		"uuid": uuid, "connection": connection, "queue": "default", "payload": payloads[0],
		"exception": exception, "failed_at": carbon.NewDateTime(carbon.Now()),
	})
	s.Require().Nil(err)
	var id uint
	s.Require().Nil(facades.DB().Table("failed_jobs").Where("uuid", uuid).Value("id", &id))

	return id
}

func (s *AdminFailedJobsTestSuite) failedCount() int64 {
	count, err := facades.DB().Table("failed_jobs").Count()
	s.Require().Nil(err)

	return count
}

func (s *AdminFailedJobsTestSuite) TestAdminsSeeFailedJobsAndPutThemBack() {
	queued := s.QueueMails()
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")
	mail := s.fail("0199f3c2-5b8d-7f3e-9a16-2d4b8e0c7f53", "database", "SMTP refused\nat line 1")
	report := s.fail("0199f3c2-5b8d-7f3e-9a16-2d4b8e0c7f54", "database", "disk full")

	page := s.Content(s.Get(admin, "/admin/failed-jobs"))
	s.Contains(page, "send_mail")
	s.Contains(page, "SMTP refused")
	s.Contains(page, `data-stat="failed">2<`)
	s.Contains(page, `data-stat="pending">0<`)
	s.Contains(page, "data-retry-all")
	filtered := s.Content(s.Get(admin, "/admin/failed-jobs?q=disk"))
	s.Contains(filtered, "0199f3c2-5b8d-7f3e-9a16-2d4b8e0c7f54")
	s.NotContains(filtered, "0199f3c2-5b8d-7f3e-9a16-2d4b8e0c7f53")

	s.PostForm(admin, "/admin/failed-jobs/"+itoaID(mail)+"/retry", "").AssertFound()
	s.Equal(int64(1), s.failedCount())
	s.Len(queued(), 1, "the job is back on its queue")
	s.Contains(queued()[0], `"signature":"send_mail"`)
	s.Contains(s.Content(s.Get(admin, "/admin/failed-jobs")), `data-stat="pending">1<`)
	logged, err := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", "admin.failed_job_retried").Count()
	s.Nil(err)
	s.Equal(int64(1), logged)

	s.PostForm(admin, "/admin/failed-jobs/"+itoaID(mail)+"/retry", "").AssertFound()
	s.Len(queued(), 1, "a second retry finds nothing")

	res, err := s.Http(s.T()).WithCookie(admin).Delete("/admin/failed-jobs/"+itoaID(report), nil)
	s.Nil(err)
	res.AssertFound()
	s.Equal(int64(0), s.failedCount())
	s.Len(queued(), 1)

	missing, err := s.Http(s.T()).WithCookie(admin).Delete("/admin/failed-jobs/99999", nil)
	s.Nil(err)
	missing.AssertNotFound()
	s.Get(nil, "/admin/failed-jobs").AssertFound()
}

func (s *AdminFailedJobsTestSuite) TestJobsTheQueueCannotTakeStayFailed() {
	queued := s.QueueMails()
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")
	lost := s.fail("0199f3c2-5b8d-7f3e-9a16-2d4b8e0c7f60", "gone", "timeout")
	s.fail("0199f3c2-5b8d-7f3e-9a16-2d4b8e0c7f61", "database", "timeout")

	s.PostForm(admin, "/admin/failed-jobs/"+itoaID(lost)+"/retry", "").AssertFound()
	s.Equal(int64(2), s.failedCount())

	s.PostForm(admin, "/admin/failed-jobs/retry-all", "").AssertFound()
	s.Equal(int64(1), s.failedCount())
	s.Len(queued(), 1)
	var left string
	s.Nil(facades.DB().Table("failed_jobs").Value("uuid", &left))
	s.True(strings.HasSuffix(left, "7f60"))
}
