package services

import (
	"context"
	"fmt"
	"strings"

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

// backupS3Config is the bucket's disk config, as the s3 driver reads it.
func backupS3Config() map[string]string {
	settings := NewSettingsService()
	cfg := map[string]string{
		"key":            settings.String(nil, "backup.s3_key"),
		"secret":         settings.String(nil, "backup.s3_secret"),
		"region":         settings.String(nil, "backup.s3_region"),
		"bucket":         settings.String(nil, "backup.s3_bucket"),
		"endpoint":       strings.TrimRight(settings.String(nil, "backup.s3_endpoint"), "/"),
		"use_path_style": settings.String(nil, "backup.s3_path_style"),
	}
	// The driver wants a bucket URL even though backups never link to it.
	cfg["url"] = cfg["endpoint"]
	if cfg["url"] == "" && cfg["bucket"] != "" {
		cfg["url"] = fmt.Sprintf("https://%s.s3.%s.amazonaws.com", cfg["bucket"], cfg["region"])
	}

	return cfg
}

func newBackupS3() (filesystem.Driver, error) {
	return goravels3.NewS3(context.Background(), diskOverride{Config: facades.Config(), disk: BackupS3Disk, values: backupS3Config()}, BackupS3Disk)
}

func newBackupS3Stream() (StreamDisk, error) {
	cfg := backupS3Config()

	return newS3StreamWith(BackupS3Disk, func(key string) string { return cfg[key] })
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
