package feature

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goravel/framework/contracts/queue"
	frameworkerrors "github.com/goravel/framework/errors"
	"github.com/goravel/framework/facades"
	frameworkqueue "github.com/goravel/framework/queue"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/jobs"
	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/tests"
)

// Production plumbing: health probe, housekeeping and queued mail.
type OperationsTestSuite struct {
	tests.FeatureSuite
}

func TestOperationsTestSuite(t *testing.T) {
	suite.Run(t, new(OperationsTestSuite))
}

func (s *OperationsTestSuite) SetupTest() {
	s.TruncateAllTables()
}

// /up (liveness) and /ready (readiness) answer 200 JSON without minting a
// session, even in maintenance mode.
func (s *OperationsTestSuite) TestHealthProbe() {
	for _, maintenance := range []string{"false", "true"} {
		s.Empty(services.NewSettingsService().Update(map[string]string{"app.maintenance": maintenance}))

		for _, path := range []string{"/up", "/ready"} {
			res, err := s.Http(s.T()).Get(path)
			s.Nil(err)
			res.AssertOk()
			s.Empty(res.Headers().Get("Set-Cookie"), path)

			body, err := res.Content()
			s.Nil(err)
			var payload map[string]string
			s.Nil(json.Unmarshal([]byte(body), &payload))
			s.Equal("ok", payload["status"], path)
		}
	}
}

// Live reload (air) only with APP_ENV=local and DEV_LIVE_RELOAD=true: the
// event stream sends the boot id and pages load dev-reload.js; otherwise
// the stream is a 404 and pages load nothing. /up never tells the boot.
func (s *OperationsTestSuite) TestLiveReloadOnlyLocal() {
	config := facades.Config()
	env := config.GetString("app.env")
	defer config.Add("app.env", env)
	streamFor := support.LiveReloadStreamFor
	support.LiveReloadStreamFor = 0 // the stream ends after its first event
	defer func() { support.LiveReloadStreamFor = streamFor }()

	cases := []struct {
		env, flag string
		on        bool
	}{
		{"testing", "", false},
		{"production", "true", false},
		{"local", "", false},
		{"local", "true", true},
	}
	for _, c := range cases {
		name := c.env + " " + c.flag
		config.Add("app.env", c.env)
		s.T().Setenv("DEV_LIVE_RELOAD", c.flag)

		stream, err := s.Http(s.T()).Get(support.LiveReloadPath)
		s.Nil(err)
		if c.on {
			stream.AssertOk()
			s.Equal("text/event-stream", stream.Headers().Get("Content-Type"), name)
			s.Equal("retry: 500\ndata: "+support.BootID+"\n\n", s.Content(stream), name)
			s.Empty(stream.Headers().Get("Set-Cookie"), "no session for the stream")
		} else {
			stream.AssertNotFound()
		}

		up, err := s.Http(s.T()).Get("/up")
		s.Nil(err)
		s.NotContains(s.Content(up), support.BootID, name)

		login, err := s.Http(s.T()).Get("/login")
		s.Nil(err)
		s.Equal(c.on, strings.Contains(s.Content(login), "/ui/dev-reload.js"), name)
	}
}

// Once shutdown begins the instance is no longer ready (the load balancer
// drains it) but still alive, so it is not restarted mid-drain.
func (s *OperationsTestSuite) TestReadinessDropsWhileDraining() {
	support.StartDraining()
	defer support.StopDraining()

	ready, err := s.Http(s.T()).Get("/ready")
	s.Nil(err)
	ready.AssertServiceUnavailable()
	s.Contains(s.Content(ready), "draining")

	alive, err := s.Http(s.T()).Get("/up")
	s.Nil(err)
	alive.AssertOk()
}

// app:prune drops stale rows and keeps live ones.
func (s *OperationsTestSuite) TestPruneRemovesStaleRowsOnly() {
	now := carbon.Now()
	at := func(c *carbon.Carbon) *carbon.DateTime { return carbon.NewDateTime(c) }

	user := models.User{Name: "Ayu", Email: "ayu@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(&user))

	s.Nil(facades.Orm().Query().Create(&[]models.AuthToken{
		{Email: "old@example.com", Purpose: services.PurposeLogin, TokenHash: "old", ExpiresAt: at(now.Copy().SubDays(3))},
		{Email: "live@example.com", Purpose: services.PurposeLogin, TokenHash: "live", ExpiresAt: at(now.Copy().AddMinutes(10))},
	}))
	s.Nil(facades.Orm().Query().Create(&[]models.AdminAuthToken{
		{Email: "old@example.com", TokenHash: "old", ExpiresAt: at(now.Copy().SubDays(3))},
		{Email: "live@example.com", TokenHash: "live", ExpiresAt: at(now.Copy().AddMinutes(10))},
	}))
	s.Nil(facades.Orm().Query().Create(&[]models.Notification{
		{UserID: user.ID, Type: "t", Title: "old read", ReadAt: at(now.Copy().SubDays(100)), CreatedAt: at(now.Copy().SubDays(120))},
		{UserID: user.ID, Type: "t", Title: "old unread", CreatedAt: at(now.Copy().SubDays(120))},
		{UserID: user.ID, Type: "t", Title: "new read", ReadAt: at(now), CreatedAt: at(now)},
	}))

	s.Nil(facades.Artisan().Call("--no-ansi app:prune"))

	var tokens []models.AuthToken
	s.Nil(facades.Orm().Query().Find(&tokens))
	s.Len(tokens, 1)
	s.Equal("live", tokens[0].TokenHash)

	var adminTokens []models.AdminAuthToken
	s.Nil(facades.Orm().Query().Find(&adminTokens))
	s.Len(adminTokens, 1)
	s.Equal("live", adminTokens[0].TokenHash)

	var notifications []models.Notification
	s.Nil(facades.Orm().Query().Order("id").Find(&notifications))
	s.Len(notifications, 2)
	s.Equal("old unread", notifications[0].Title)
	s.Equal("new read", notifications[1].Title)
}

// The activity log keeps a year by default and is pruned a batch at a time;
// every old row goes, whatever the batch size, and newer ones stay.
func (s *OperationsTestSuite) TestActivityLogPrunedInBatches() {
	s.Equal(365, services.NewSettingsService().Int(nil, "prune.activity_logs_days"))
	saved := services.PruneBatchSize
	services.PruneBatchSize = 4
	defer func() { services.PruneBatchSize = saved }()

	now := carbon.Now()
	var rows []models.ActivityLog
	for i := 0; i < 11; i++ {
		rows = append(rows, models.ActivityLog{ActorType: "user", Action: "auth.login", CreatedAt: carbon.NewDateTime(now.Copy().SubDays(400 + i))})
	}
	rows = append(rows, models.ActivityLog{ActorType: "user", Action: "auth.login", CreatedAt: carbon.NewDateTime(now.Copy().SubDays(10))})
	s.Nil(facades.Orm().Query().Create(&rows))

	result, err := services.NewPruneService().Prune()
	s.Nil(err)
	s.Equal(int64(11), result["activity_logs"])
	count, err := facades.Orm().Query().Model(&models.ActivityLog{}).Count()
	s.Nil(err)
	s.Equal(int64(1), count)
}

// With the database connection, MailService.Send stores a job instead of
// talking to SMTP inside the request; template errors still fail fast.
func (s *OperationsTestSuite) TestMailIsQueued() {
	previous := facades.Config().GetString("queue.default")
	facades.Config().Add("queue.default", "database")
	defer facades.Config().Add("queue.default", previous)

	mail := services.NewMailService()
	s.Nil(mail.Send("auth.magic_link", "en", "ayu@example.com", map[string]string{"link": "https://x.test/l"}))
	s.NotNil(mail.Send("nope.nope", "en", "ayu@example.com", nil))

	count, err := facades.DB().Table("jobs").Count()
	s.Nil(err)
	s.Equal(int64(1), count)
}

// SMTP failures retry with growing backoff, then give up.
func (s *OperationsTestSuite) TestSendMailRetryPolicy() {
	job := &jobs.SendMail{}
	smtpDown := errors.New("dial tcp: connection refused")

	var last time.Duration
	for attempt := 1; attempt < jobs.SendMailMaxAttempts; attempt++ {
		retry, delay := job.ShouldRetry(smtpDown, attempt, 3)
		s.True(retry)
		s.Greater(delay, last)
		last = delay
	}

	retry, _ := job.ShouldRetry(smtpDown, jobs.SendMailMaxAttempts, 3)
	s.False(retry)
}

// queueMail puts one mail on the database queue and returns its driver.
func (s *OperationsTestSuite) queueMail() queue.Driver {
	s.Nil(facades.Queue().Job(&jobs.SendMail{}, []queue.Arg{
		{Type: "string", Value: "ayu@example.com"},
		{Type: "string", Value: "Hi"},
		{Type: "string", Value: "<p>Hi</p>"},
	}).OnConnection("database").Dispatch())
	// Due already: MySQL rounds available_at up to the next second.
	s.makeJobsDue()
	driver, err := facades.Queue().Connection("database")
	s.Require().Nil(err)

	return driver
}

func (s *OperationsTestSuite) makeJobsDue() {
	_, err := facades.DB().Table("jobs").Where("queue", "default").
		Update(map[string]any{"available_at": carbon.NewDateTime(carbon.Now().SubMinute())})
	s.Nil(err)
}

// A job left reserved by a worker that died is handed out again after
// retry_after; one reserved recently (still being worked on) is not.
func (s *OperationsTestSuite) TestJobOfDeadWorkerIsRecovered() {
	driver := s.queueMail()
	_, err := driver.Pop("default")
	s.Require().Nil(err)

	reservedAgo := func(seconds int) {
		_, err := facades.DB().Table("jobs").Where("queue", "default").
			Update(map[string]any{"reserved_at": carbon.NewDateTime(carbon.Now().SubSeconds(seconds))})
		s.Nil(err)
	}
	retryAfter := facades.Config().GetInt("queue.connections.database.retry_after")
	s.Greater(retryAfter, int((jobs.SMTPDialTimeout + jobs.SMTPSendTimeout).Seconds()))

	reservedAgo(retryAfter - 30)
	_, err = driver.Pop("default")
	s.ErrorIs(err, frameworkerrors.QueueDriverNoJobFound)

	reservedAgo(retryAfter + 30)
	job, err := driver.Pop("default")
	s.Require().Nil(err)
	s.Equal(2, job.Attempts())
}

// Workers popping side by side each get their own job, and deleting it never
// fails (a deadlock on MySQL would run the job again after retry_after).
func (s *OperationsTestSuite) TestWorkersNeverShareAJob() {
	const total = 40
	var driver queue.Driver
	for range total {
		driver = s.queueMail()
	}

	var taken atomic.Int64
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			for {
				job, err := driver.Pop("default")
				if errors.Is(err, frameworkerrors.QueueDriverNoJobFound) {
					return
				}
				if !s.NoError(err) {
					return
				}
				taken.Add(1)
				s.Equal(1, job.Attempts())
				s.NoError(job.Delete())
			}
		})
	}
	workers.Wait()
	s.Equal(int64(total), taken.Load())
}

// Fails once Goravel's own database driver recovers expired reservations:
// then drop support.QueueDatabase.
func (s *OperationsTestSuite) TestFrameworkDatabaseQueueIsStillBroken() {
	s.queueMail()
	_, err := facades.DB().Table("jobs").Where("queue", "default").
		Update(map[string]any{"reserved_at": carbon.NewDateTime(carbon.Now().SubDays(1))})
	s.Nil(err)
	driver, err := frameworkqueue.NewDatabase(frameworkqueue.NewConfig(facades.Config()), facades.DB(),
		facades.Queue().JobStorer(), facades.App().GetJson(), "database")
	s.Require().Nil(err)
	_, err = driver.Pop("default")
	s.Error(err)
}

// The worker puts a failed mail back on the queue with the job's backoff,
// tries it SendMailMaxAttempts times (not the worker's own tries), then
// records it in failed_jobs.
func (s *OperationsTestSuite) TestFailedMailIsReleasedThenRecorded() {
	// Nothing listens on port 1: every delivery fails.
	config, settings := facades.Config(), jobs.SMTPSettings
	mailDriver := config.GetString("mail.driver")
	config.Add("mail.driver", "smtp")
	jobs.SMTPSettings = func() jobs.SMTP { return jobs.SMTP{Host: "127.0.0.1", Port: 1} }
	defer func() {
		config.Add("mail.driver", mailDriver)
		jobs.SMTPSettings = settings
	}()

	driver := s.queueMail()
	worker := facades.Queue().Worker(queue.Args{Connection: "database", Tries: 3})
	for attempt := 1; attempt <= jobs.SendMailMaxAttempts; attempt++ {
		job, err := driver.Pop("default")
		s.Require().Nil(err)
		released, err := worker.Process(context.Background(), job)
		if attempt == jobs.SendMailMaxAttempts {
			s.False(released)
			s.ErrorIs(err, frameworkerrors.QueueFailedToCallJob)
			break
		}
		s.Nil(err)
		s.True(released)
		_, err = driver.Pop("default")
		s.ErrorIs(err, frameworkerrors.QueueDriverNoJobFound, "the retry waits for its backoff")

		s.makeJobsDue()
	}

	for table, want := range map[string]int64{"jobs": 0, "failed_jobs": 1} {
		count, err := facades.DB().Table(table).Count()
		s.Nil(err)
		s.Equal(want, count, table)
	}
}
