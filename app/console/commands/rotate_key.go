package commands

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/facades"

	"goravel/app/services"
)

// RotateKey re-encrypts the data sealed with APP_KEY after APP_KEY was
// replaced (e.g. it leaked):
//
//  1. put the new key in APP_KEY (.env), keep the old one at hand;
//  2. OLD_APP_KEY=<old key> ./server artisan app:rotate-key   (--dry-run first)
//  3. restart the app; run step 2 once more to catch values written with
//     the old key before the restart (already rotated ones are skipped).
//
// It is meant to run beside the live app: 2FA secrets are swapped only if
// unchanged since read (a concurrent setup wins), KYC files are only ever
// added under new names, and values the app writes with either key during
// the switch are caught by the second run.
//
// The old key comes from the environment, not a flag, so it stays out of
// the shell history and the process list.
type RotateKey struct {
}

func (r *RotateKey) Signature() string {
	return "app:rotate-key"
}

func (r *RotateKey) Description() string {
	return "Re-encrypt secret settings, 2FA secrets and KYC files from OLD_APP_KEY to the current APP_KEY"
}

func (r *RotateKey) Extend() command.Extend {
	return command.Extend{
		Flags: []command.Flag{
			&command.BoolFlag{Name: "dry-run", Usage: "count what would be rotated, write nothing"},
			&command.IntFlag{Name: "batch", Value: 200, Usage: "rows per query"},
			&command.IntFlag{Name: "pause", Value: 20, Usage: "milliseconds to wait between batches"},
		},
	}
}

func (r *RotateKey) Handle(ctx console.Context) error {
	old := os.Getenv("OLD_APP_KEY")
	if old == "" {
		return errors.New("set OLD_APP_KEY to the previous APP_KEY (APP_KEY must already hold the new one)")
	}

	rotation := &services.KeyRotation{
		Old: old, New: facades.Config().GetString("app.key"), DryRun: ctx.OptionBool("dry-run"),
		Batch: ctx.OptionInt("batch"), Pause: time.Duration(ctx.OptionInt("pause")) * time.Millisecond,
	}
	started := time.Now()
	result, err := rotation.Run()
	for _, name := range []string{"settings", "users", "admins", "kyc_files"} {
		if count, ok := result[name]; ok {
			ctx.Info(fmt.Sprintf("%-10s rotated %d, already current %d, unreadable %d", name, count.Rotated, count.Current, count.Failed))
		}
	}
	if err != nil {
		return err
	}

	failed := 0
	for _, count := range result {
		failed += count.Failed
	}
	mode := "done"
	if rotation.DryRun {
		mode = "dry run, nothing written"
	}
	ctx.Info(fmt.Sprintf("%s in %s", mode, time.Since(started).Round(time.Millisecond)))
	if failed > 0 {
		return fmt.Errorf("%d value(s) open with neither key and were left as they are", failed)
	}

	return nil
}
