package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/filesystem"
	"github.com/goravel/framework/facades"
	goravels3 "github.com/goravel/s3"
)

// BackupS3Disk is backup.disk "s3": an S3-compatible bucket (AWS S3, R2,
// MinIO, ...) set in Settings › Features › Backup, the AWS_* variables of
// the uploads disk its fallback. It is built from the settings on every use
// (the storage facade caches a disk for the life of the process), so saved
// credentials apply at once.
const BackupS3Disk = "backup_s3"

// backupS3Keys maps the bucket's settings to the s3 driver's config keys.
var backupS3Keys = map[string]string{
	"backup.s3_key":        "key",
	"backup.s3_secret":     "secret",
	"backup.s3_region":     "region",
	"backup.s3_bucket":     "bucket",
	"backup.s3_endpoint":   "endpoint",
	"backup.s3_path_style": "use_path_style",
}

// backupS3Config is the bucket's disk config, as the s3 driver reads it.
// over (a form not saved yet) wins over the saved settings the way saving
// it would: an empty secret keeps the saved one, another empty field falls
// back to its AWS_* variable.
func backupS3Config(over map[string]string) map[string]string {
	settings := NewSettingsService()
	cfg := map[string]string{}
	for setting, key := range backupS3Keys {
		cfg[key] = settings.String(nil, setting)
		value, set := over[setting]
		if value = strings.TrimSpace(value); !set || (value == "" && key == "secret") {
			continue
		}
		if value == "" {
			field, _ := SettingSpec(setting)
			value, _ = EnvOverride(field.Env)
		}
		cfg[key] = value
	}
	cfg["endpoint"] = strings.TrimRight(cfg["endpoint"], "/")
	// The driver wants a bucket URL even though backups never link to it.
	cfg["url"] = cfg["endpoint"]
	if cfg["url"] == "" && cfg["bucket"] != "" {
		cfg["url"] = fmt.Sprintf("https://%s.s3.%s.amazonaws.com", cfg["bucket"], cfg["region"])
	}

	return cfg
}

func newBackupS3() (filesystem.Driver, error) {
	return openBackupS3(backupS3Config(nil))
}

func openBackupS3(cfg map[string]string) (filesystem.Driver, error) {
	return goravels3.NewS3(context.Background(), diskOverride{Config: facades.Config(), disk: BackupS3Disk, values: cfg}, BackupS3Disk)
}

func newBackupS3Stream() (StreamDisk, error) {
	cfg := backupS3Config(nil)

	return newS3StreamWith(BackupS3Disk, func(key string) string { return cfg[key] })
}

// BackupS3Ready reports whether the saved bucket has a name and a key pair.
func BackupS3Ready() bool {
	return backupS3Usable(backupS3Config(nil))
}

func backupS3Usable(cfg map[string]string) bool {
	return cfg["bucket"] != "" && cfg["key"] != "" && cfg["secret"] != ""
}

// ErrBackupTestNotSet: the disk has nothing to test yet.
var ErrBackupTestNotSet = errors.New("ui.features.backup_test_not_set")

// TestBackupDisk writes, finds and deletes a small file in the backup
// folder: "local" on this server, "s3" with s3 (the form's bucket fields)
// over the saved ones, "gdrive" with the connected account. It proves the
// archives can go there.
func TestBackupDisk(disk string, s3 map[string]string) error {
	var driver filesystem.Driver
	var err error
	switch disk {
	case "local":
		driver, err = Disk("local")
	case "s3":
		cfg := backupS3Config(s3)
		if !backupS3Usable(cfg) {
			return ErrBackupTestNotSet
		}
		driver, err = openBackupS3(cfg)
	case "gdrive":
		if NewSettingsService().String(nil, "gdrive.refresh_token") == "" {
			return ErrBackupTestNotSet
		}
		driver, err = Disk("gdrive")
	default:
		return fmt.Errorf("backup disk %q has no connection test", disk)
	}
	if err != nil {
		return err
	}
	key := BackupFolder + "/.connection-test"
	if err := driver.Put(key, "connection test "+time.Now().UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	if !driver.Exists(key) {
		return errors.New("the test file was written but cannot be found")
	}
	if err := driver.Delete(key); err != nil {
		return fmt.Errorf("delete: %w", err)
	}

	return nil
}

// diskOverride answers one disk's keys (filesystems.disks.<disk>.<key>)
// from values, everything else from the app config.
type diskOverride struct {
	config.Config
	disk   string
	values map[string]string
}

func (r diskOverride) lookup(path string) (string, bool) {
	key, ok := strings.CutPrefix(path, "filesystems.disks."+r.disk+".")
	if !ok {
		return "", false
	}
	value, set := r.values[key]

	return value, set
}

func (r diskOverride) GetString(path string, defaultValue ...string) string {
	if value, ok := r.lookup(path); ok {
		return value
	}

	return r.Config.GetString(path, defaultValue...)
}

func (r diskOverride) GetBool(path string, defaultValue ...bool) bool {
	if value, ok := r.lookup(path); ok && value != "" {
		return value == "true"
	}

	return r.Config.GetBool(path, defaultValue...)
}
