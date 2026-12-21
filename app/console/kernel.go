package console

import (
	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/schedule"
	"github.com/goravel/framework/facades"

	"goravel/app/console/commands"
)

type Kernel struct {
}

// Schedule runs on every instance with RUN_SCHEDULER on. OnOneServer takes a
// cache lock per run, so with a shared cache store (redis) one instance
// runs each job; on the per-process memory store it guards nothing, and
// the jobs below stay safe anyway (each is idempotent or claims its rows).
func (kernel Kernel) Schedule() []schedule.Event {
	return []schedule.Event{
		// Housekeeping; idempotent, so overlapping instances are harmless.
		facades.Schedule().Command("app:prune").Cron(facades.Config().GetString("prune.schedule", "0 3 * * *")).SkipIfStillRunning().OnOneServer(),
		// Announce news whose publication time has come (D23); each article
		// is claimed atomically, so several instances never notify twice.
		facades.Schedule().Command("news:notify").EveryMinute().SkipIfStillRunning().OnOneServer(),
		// Applications: reminders that are due, and tasks falling due in each
		// assignee's timezone; rows are claimed atomically.
		facades.Schedule().Command("reminders:send").EveryMinute().SkipIfStillRunning().OnOneServer(),
		facades.Schedule().Command("tasks:notify-due").EveryFiveMinutes().SkipIfStillRunning().OnOneServer(),
		// Billing heartbeat (D25): renewal invoices, reminders, expiries.
		facades.Schedule().Command("billing:run").EveryFiveMinutes().SkipIfStillRunning().OnOneServer(),
		// Queue jobs left reserved by a worker that died go back to the queue.
		facades.Schedule().Command("queue:release-stale").EveryFiveMinutes().SkipIfStillRunning().OnOneServer(),
		// Admin alerts (feature "alerts"); each kind waits out its cooldown.
		facades.Schedule().Command("admin:alerts").EveryFiveMinutes().SkipIfStillRunning().OnOneServer(),
		// Backups (feature "backup"); a no-op while the feature is off. Runs,
		// restores and deletions share a database lock, so instances never
		// overlap whatever the cache store.
		facades.Schedule().Command("app:backup").Cron(facades.Config().GetString("backup.schedule", "30 2 * * *")).SkipIfStillRunning().OnOneServer(),
	}
}

func (kernel Kernel) Commands() []console.Command {
	return []console.Command{
		&commands.MailPreview{},
		&commands.AdminCreate{},
		&commands.AdminRole{},
		&commands.Prune{},
		&commands.NewsNotify{},
		&commands.RemindersSend{},
		&commands.TasksNotifyDue{},
		&commands.BillingRun{},
		&commands.QueueRelease{},
		&commands.AdminAlerts{},
		&commands.RotateKey{},
		&commands.Backup{},
		&commands.BackupCheck{},
		&commands.Restore{},
		&commands.Serve{},
	}
}
