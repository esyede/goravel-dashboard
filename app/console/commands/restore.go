package commands

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/facades"

	"goravel/app/services"
)

// Restore puts a backup back: it runs the migrations, then replaces every
// row and the uploads with the archive's. Stop the app first: it refuses
// while servers are running (see services.RunningInstances). The database may be another
// engine than the one the backup was taken on. APP_KEY must be the key of
// the server the backup came from (or OLD_APP_KEY, after a rotation): the
// archive is sealed with it, and opened and authenticated whole before the
// migrations run or any row is touched. A plain zip (a backup older than
// format 4, or a download from the panel) is refused unless
// --allow-unencrypted: nothing proves it was not edited.
//
//	./server artisan app:restore backup-20260101-023000.zip   (on the backup disk)
//	./server artisan app:restore /path/to/backup-....zip      (a local file)
type Restore struct {
}

func (r *Restore) Signature() string {
	return "app:restore"
}

func (r *Restore) Description() string {
	return "Replace the database and the uploads with a backup (a .zip file, or a name on the backup disk)"
}

func (r *Restore) Extend() command.Extend {
	return command.Extend{
		Flags: []command.Flag{
			&command.BoolFlag{Name: "force", Usage: "do not ask for confirmation"},
			&command.BoolFlag{Name: "allow-unencrypted", Usage: "restore a plain zip (an older backup, or a download), which nothing authenticates"},
			&command.BoolFlag{Name: "while-running", Usage: "restore even though app servers are running (they keep stale caches and may write during the restore)"},
		},
	}
}

// serversStopped: servers left running would write into the tables being
// replaced and keep serving what they cached from the old data.
func serversStopped(ctx console.Context) error {
	if ctx.OptionBool("while-running") {
		return nil
	}
	running, err := services.RunningInstances()
	if err != nil {
		return fmt.Errorf("check for running servers: %w", err)
	}
	if len(running) > 0 {
		return fmt.Errorf("stop the app first: %d server(s) running (%s). A server that died stops counting "+
			"within 90 seconds; --while-running restores anyway", len(running), strings.Join(running, ", "))
	}

	return nil
}

func (r *Restore) Handle(ctx console.Context) error {
	source := ctx.Argument(0)
	if source == "" {
		return errors.New("give the backup: a .zip file or the name of a backup on the backup disk")
	}
	if err := serversStopped(ctx); err != nil {
		return err
	}

	backups := services.NewBackupService()
	work, err := os.MkdirTemp("", "restore-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	path := source
	if _, err := os.Stat(source); err != nil {
		if path, err = backups.Fetch(source, work); err != nil {
			return fmt.Errorf("%s is not a file nor a backup on disk %q: %w", source, services.BackupDiskName(), err)
		}
	}
	if path, err = backups.Unseal(path, work, ctx.OptionBool("allow-unencrypted")); err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}
	if !ctx.OptionBool("force") && !ctx.Confirm(fmt.Sprintf(
		"Every row of database %q and the uploads will be replaced with %s. Continue?",
		facades.Config().GetString("database.default"), source,
	)) {
		ctx.Info("Nothing restored.")
		return nil
	}

	if err := facades.Artisan().Call("migrate"); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	// Again: a server may have started during the prompt or the migrations.
	if err := serversStopped(ctx); err != nil {
		return err
	}
	result, err := backups.Restore(path, true) // opened above
	if errors.Is(err, services.ErrBackupRunning) {
		ctx.Warning("A backup or restore is running; try again when it ends.")
		return nil
	}
	if err != nil {
		return err
	}
	services.LogBackupRestored(result.CreatedAt)
	tables := make([]string, 0, len(result.Tables))
	rows := int64(0)
	for table, count := range result.Tables {
		tables = append(tables, table)
		rows += count
	}
	sort.Strings(tables)
	for _, table := range tables {
		ctx.Line(fmt.Sprintf("  %-28s %d", table, result.Tables[table]))
	}
	ctx.Info(fmt.Sprintf("Restored the backup of %s (%s): %d rows in %d tables, %d uploads.",
		result.CreatedAt.Format("2006-01-02 15:04:05 MST"), result.Database, rows, len(tables), result.Uploads))
	ctx.Warning("Restart the app so every server drops what it cached.")

	return nil
}
