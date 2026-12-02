package console

import (
	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/schedule"
	"github.com/goravel/framework/facades"

	"goravel/app/console/commands"
)

type Kernel struct {
}

func (kernel Kernel) Schedule() []schedule.Event {
	return []schedule.Event{
		// Housekeeping; idempotent, so overlapping instances are harmless.
		facades.Schedule().Command("app:prune").Cron(facades.Config().GetString("prune.schedule", "0 3 * * *")).SkipIfStillRunning(),
		// Announce news whose publication time has come (D23); each article
		// is claimed atomically, so several instances never notify twice.
		facades.Schedule().Command("news:notify").EveryMinute().SkipIfStillRunning(),
		// Billing heartbeat (D25): renewal invoices, reminders, expiries.
		facades.Schedule().Command("billing:run").EveryFiveMinutes().SkipIfStillRunning(),
		// Backups (feature "backup"); a no-op while the feature is off.
		facades.Schedule().Command("app:backup").Cron(facades.Config().GetString("backup.schedule", "30 2 * * *")).SkipIfStillRunning(),
	}
}

func (kernel Kernel) Commands() []console.Command {
	return []console.Command{
		&commands.MailPreview{},
		&commands.AdminCreate{},
		&commands.Prune{},
		&commands.NewsNotify{},
		&commands.BillingRun{},
		&commands.RotateKey{},
		&commands.Backup{},
		&commands.Restore{},
		&commands.Serve{},
	}
}
