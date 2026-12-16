package services

import (
	"fmt"
	"time"

	contractsqueue "github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/jobs"
	"goravel/app/models"
	"goravel/app/support"
)

// Admin alerts tell the admins when background work goes wrong: jobs
// failing for good, a queue nobody works, payments billing had to refuse.
// Each kind waits out a cooldown, so a storm is one mail, and the next mail
// counts everything since the last one.
const (
	AlertBackup     = "backup_unhealthy"
	AlertFailedJobs = "failed_jobs"
	AlertQueueStuck = "queue_stuck"
	AlertPayments   = "payments_refused"
)

var alertKinds = []string{AlertFailedJobs, AlertQueueStuck, AlertPayments, AlertBackup}

// AlertShownHours is how long an alert shows on the dashboard.
const AlertShownHours = 24

type AdminAlertService struct{}

func NewAdminAlertService() *AdminAlertService {
	return &AdminAlertService{}
}

// Check raises what is wrong now and answers the kinds sent.
func (r *AdminAlertService) Check() ([]string, error) {
	settings := NewSettingsService()
	if !settings.Bool(nil, FeatureSettingKey(FeatureAlerts)) {
		return nil, nil
	}
	// Instances that each run the schedule take turns: the cooldown is a
	// read then a write, so two at once would both mail.
	lock := NewDBLock("admin_alerts", 5*time.Minute)
	if !lock.Get() {
		return nil, nil
	}
	defer lock.Release()
	now := carbon.Now()
	cooldown := settings.Int(nil, "alerts.cooldown_minutes")
	var raised []string
	for _, kind := range alertKinds {
		var last models.AdminAlert
		if err := facades.Orm().Query().Where("kind", kind).OrderByDesc("id").First(&last); err != nil {
			return raised, err
		}
		if last.ID != 0 && last.CreatedAt != nil && last.CreatedAt.Gt(now.Copy().SubMinutes(cooldown)) {
			continue
		}
		since := now.Copy().SubMinutes(cooldown)
		if last.ID != 0 && last.CreatedAt != nil {
			since = last.CreatedAt.Carbon.Copy()
		}
		// One kind failing to measure (a queue driver down) must not
		// silence the others.
		count, err := r.measure(kind, since, now)
		if err != nil {
			facades.Log().Error(fmt.Sprintf("admin alert check %s: %v", kind, err))
			continue
		}
		if count > 0 {
			r.raise(kind, count, now)
			if kind == AlertQueueStuck {
				r.resendHeartbeat()
			}
			raised = append(raised, kind)
		}
	}

	return raised, nil
}

func (r *AdminAlertService) measure(kind string, since, now *carbon.Carbon) (uint64, error) {
	after := carbon.NewDateTime(since)
	switch kind {
	case AlertFailedJobs:
		count, err := facades.Orm().Query().Table(failedJobsTable()).Where("failed_at > ?", after).Count()
		return uint64(count), err
	case AlertQueueStuck:
		return r.queueStuck(now)
	case AlertBackup:
		if !FeatureEnabled(nil, FeatureBackup) {
			return 0, nil
		}
		issue, err := NewBackupService().HealthIssue()
		if err != nil {
			facades.Log().Error("backup health check failed: " + err.Error())
			return 1, nil
		}
		if issue != "" {
			facades.Log().Warning("backup unhealthy: " + issue)
			return 1, nil
		}
		return 0, nil
	default:
		count, err := facades.Orm().Query().Model(&models.PaymentEvent{}).Where("created_at > ?", after).
			WhereIn("outcome", []any{PaymentOutcomeAmount, PaymentOutcomeSignature}).Count()
		return uint64(count), err
	}
}

// queueStuck answers how many minutes the queue's test job has waited, once
// that is longer than allowed, and sends a fresh one once the last has run:
// a test job tells whether a worker takes jobs whatever the driver, where
// only the database queue can be counted.
func (r *AdminAlertService) queueStuck(now *carbon.Carbon) (uint64, error) {
	connection := facades.Config().GetString("queue.default")
	if connection == "" || facades.Config().GetString("queue.connections."+connection+".driver") == "sync" {
		return 0, nil
	}
	queue := facades.Config().GetString("queue.connections."+connection+".queue", "default")

	var beat models.QueueHeartbeat
	if err := facades.Orm().Query().Where("connection", connection).Where("queue", queue).First(&beat); err != nil {
		return 0, err
	}
	if beat.ID != 0 && beat.SeenAt == nil && beat.SentAt != nil {
		waited := int(beat.SentAt.DiffAbsInMinutes(now))
		if waited >= NewSettingsService().Int(nil, "alerts.queue_stuck_minutes") {
			return uint64(waited), nil
		}
		return 0, nil
	}

	sent := carbon.NewDateTime(now.Copy())
	if beat.ID == 0 {
		beat = models.QueueHeartbeat{Connection: connection, Queue: queue, SentAt: sent}
		if err := facades.Orm().Query().Create(&beat); err != nil {
			return 0, err
		}
	} else if _, err := facades.Orm().Query().Model(&models.QueueHeartbeat{}).Where("id", beat.ID).
		Update(map[string]any{"sent_at": sent, "seen_at": nil}); err != nil {
		return 0, err
	}

	return 0, facades.Queue().Job(&jobs.QueueHeartbeat{}, []contractsqueue.Arg{{Type: "uint", Value: beat.ID}}).
		OnConnection(connection).OnQueue(queue).Dispatch()
}

// resendHeartbeat sends the stuck queue's test job again: the first may
// be lost (a queue flushed, the job deleted), which would otherwise read as
// stuck forever. The wait still counts from the first.
func (r *AdminAlertService) resendHeartbeat() {
	connection := facades.Config().GetString("queue.default")
	queue := facades.Config().GetString("queue.connections."+connection+".queue", "default")
	var beat models.QueueHeartbeat
	if err := facades.Orm().Query().Where("connection", connection).Where("queue", queue).First(&beat); err != nil || beat.ID == 0 {
		return
	}
	if err := facades.Queue().Job(&jobs.QueueHeartbeat{}, []contractsqueue.Arg{{Type: "uint", Value: beat.ID}}).
		OnConnection(connection).OnQueue(queue).Dispatch(); err != nil {
		facades.Log().Error(fmt.Sprintf("queue heartbeat resend: %v", err))
	}
}

// raise mails every active admin at once (through the queue, an alert
// about the queue would never leave), then records the alert. It is dated
// now, the end of what was counted, so the next count starts right after.
func (r *AdminAlertService) raise(kind string, count uint64, now *carbon.Carbon) {
	defer func() {
		if err := facades.Orm().Query().Create(&models.AdminAlert{Kind: kind, Count: count, CreatedAt: carbon.NewDateTime(now.Copy())}); err != nil {
			facades.Log().Error(fmt.Sprintf("admin alert record %s: %v", kind, err))
		}
	}()
	var admins []models.Admin
	if err := facades.Orm().Query().WhereNull("suspended_at").Get(&admins); err != nil {
		facades.Log().Error(fmt.Sprintf("admin alert recipients %s: %v", kind, err))
		return
	}
	data := map[string]string{"count": fmt.Sprint(count), "link": support.AppURL() + AlertLink(kind)}
	mail := NewMailService()
	for _, admin := range admins {
		if !admin.IsPlatformOperator() && !(kind == AlertBackup && admin.AccessRole == "backup") {
			continue
		}
		if NewMailSuppressionService().Suppressed(admin.Email) {
			continue
		}
		if err := mail.SendNow("admin.alert_"+kind, admin.Locale, admin.Email, copyData(data)); err != nil {
			facades.Log().Error(fmt.Sprintf("admin alert mail %s: %v", kind, err))
		}
	}
}

func copyData(data map[string]string) map[string]string {
	out := make(map[string]string, len(data))
	for key, value := range data {
		out[key] = value
	}

	return out
}

// AlertLink is where an admin goes to see the trouble.
func AlertLink(kind string) string {
	if kind == AlertBackup {
		return "/admin/backups"
	}
	if kind == AlertPayments {
		return "/admin/billing/invoices"
	}

	return "/admin/failed-jobs"
}

// Recent is the latest alert of each kind from the last day, newest first.
func (r *AdminAlertService) Recent() []models.AdminAlert {
	since := carbon.NewDateTime(carbon.Now().SubHours(AlertShownHours))
	var alerts []models.AdminAlert
	if err := facades.Orm().Query().Where("created_at > ?", since).OrderByDesc("id").Get(&alerts); err != nil {
		facades.Log().Error(fmt.Sprintf("admin alerts: %v", err))
		return nil
	}
	seen := map[string]bool{}
	latest := alerts[:0]
	for _, alert := range alerts {
		if !seen[alert.Kind] {
			seen[alert.Kind] = true
			latest = append(latest, alert)
		}
	}

	return latest
}
