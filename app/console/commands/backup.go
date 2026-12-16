package commands

import (
	"errors"
	"fmt"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"

	"goravel/app/services"
)

// Backup writes one archive (database + uploads) to the backup disk. The
// scheduler runs it on BACKUP_SCHEDULE; it does nothing while the "backup"
// feature is off unless --force is given.
type Backup struct {
}

func (r *Backup) Signature() string {
	return "app:backup"
}

func (r *Backup) Description() string {
	return "Back up the database and the uploads to the backup disk (feature \"backup\")"
}

func (r *Backup) Extend() command.Extend {
	return command.Extend{
		Flags: []command.Flag{
			&command.BoolFlag{Name: "force", Usage: "run even while the backup feature is off"},
		},
	}
}

func (r *Backup) Handle(ctx console.Context) error {
	if !ctx.OptionBool("force") && !services.FeatureEnabled(nil, services.FeatureBackup) {
		ctx.Info("The backup feature is off (Admin → Settings → Features); nothing to do.")
		return nil
	}

	result, err := services.NewBackupService().Run()
	if errors.Is(err, services.ErrBackupRunning) {
		ctx.Warning("A backup is already running.")
		return nil
	}
	if err != nil {
		return err
	}
	ctx.Info(fmt.Sprintf("%s/%s on disk %q: %d bytes, %d uploads (%d new, %d missing), %d old backups deleted",
		services.BackupFolder, result.Name, services.BackupDiskName(), result.Size, result.Uploads, result.Stored, result.Missing, result.Pruned))

	return nil
}

type BackupCheck struct{}

func (*BackupCheck) Signature() string { return "backup:check" }
func (*BackupCheck) Description() string {
	return "Check backup completion, freshness and archive presence for remote monitoring"
}
func (*BackupCheck) Extend() command.Extend { return command.Extend{} }

func (*BackupCheck) Handle(ctx console.Context) error {
	if !services.FeatureEnabled(nil, services.FeatureBackup) {
		return errors.New("the backup feature is off")
	}
	issue, err := services.NewBackupService().HealthIssue()
	if err != nil {
		return err
	}
	if issue != "" {
		return errors.New(issue)
	}
	ctx.Info("backup healthy")
	return nil
}
