package feature

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/goravel/framework/facades"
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
		retry, delay := job.ShouldRetry(smtpDown, attempt)
		s.True(retry)
		s.Greater(delay, last)
		last = delay
	}

	retry, _ := job.ShouldRetry(smtpDown, jobs.SendMailMaxAttempts)
	s.False(retry)
}

// A job left reserved by a worker that died goes back to the queue; one
// reserved recently (still being worked on) stays reserved.
func (s *OperationsTestSuite) TestStaleReservedJobsAreReleased() {
	insert := func(name string, reserved *carbon.Carbon) string {
		at := carbon.NewDateTime(carbon.Now())
		_, err := facades.DB().Table("jobs").Insert(map[string]any{
			"queue": "default", "payload": name, "attempts": 1,
			"reserved_at": carbon.NewDateTime(reserved), "available_at": at, "created_at": at,
		})
		s.Nil(err)
		return name
	}
	dead := insert("dead", carbon.Now().SubMinutes(40))
	busy := insert("busy", carbon.Now().SubMinutes(2))

	released, err := services.ReleaseStaleJobs(services.StaleJobAfter)
	s.Nil(err)
	s.Equal(int64(1), released)

	reserved := func(payload string) bool {
		count, err := facades.Orm().Query().Table("jobs").Where("payload", payload).WhereNotNull("reserved_at").Count()
		s.Nil(err)
		return count == 1
	}
	s.False(reserved(dead))
	s.True(reserved(busy))
}
