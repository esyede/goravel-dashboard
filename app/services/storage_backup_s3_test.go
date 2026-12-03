package services

import (
	"testing"

	"github.com/goravel/framework/contracts/config"
	"github.com/stretchr/testify/assert"
)

type stubConfig struct{ config.Config }

func (stubConfig) GetString(path string, _ ...string) string { return "app:" + path }

func (stubConfig) GetBool(string, ...bool) bool { return true }

// The backup bucket's keys come from the settings, any other from the app.
func TestDiskOverride(t *testing.T) {
	cfg := diskOverride{Config: stubConfig{}, disk: BackupS3Disk, values: map[string]string{"bucket": "b1", "use_path_style": "false", "token": ""}}
	assert.Equal(t, "b1", cfg.GetString("filesystems.disks.backup_s3.bucket"))
	assert.Equal(t, "", cfg.GetString("filesystems.disks.backup_s3.token"))
	assert.Equal(t, "app:app.timezone", cfg.GetString("app.timezone"))
	assert.Equal(t, "app:filesystems.disks.s3.bucket", cfg.GetString("filesystems.disks.s3.bucket"))
	assert.False(t, cfg.GetBool("filesystems.disks.backup_s3.use_path_style"))
	assert.True(t, cfg.GetBool("filesystems.disks.backup_s3.other"))
}
