package config

import (
	"github.com/goravel/framework/contracts/filesystem"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/path"
	s3facades "github.com/goravel/s3/facades"

	"goravel/app/services"
)

func init() {
	config := facades.Config()
	config.Add("filesystems", map[string]any{
		// Default Filesystem Disk
		//
		// Uploads (KYC photos, banner and news images) go to this disk:
		// "local" (storage/app) or "s3" (AWS S3, Cloudflare R2, MinIO and
		// other S3-compatible services). Keep an S3 bucket private: files are
		// served through the app, never from the bucket.
		"default": config.Env("FILESYSTEM_DISK", "local"),

		// Filesystem Disks
		//
		// Supported Drivers: "local", "custom" (s3)
		"disks": map[string]any{
			"local": map[string]any{
				"driver": "local",
				"root":   path.Storage("app"),
			},
			"public": map[string]any{
				"driver": "local",
				"root":   path.Storage("app/public"),
				"url":    config.Env("APP_URL", "").(string) + "/storage",
			},
			// AWS_ENDPOINT is set for S3-compatible services (R2:
			// https://<account>.r2.cloudflarestorage.com, region "auto").
			// The driver requires AWS_URL even though the app never links to
			// the bucket: the bucket URL will do.
			"s3": map[string]any{
				"driver":         "custom",
				"key":            config.Env("AWS_ACCESS_KEY_ID"),
				"secret":         config.Env("AWS_ACCESS_KEY_SECRET"),
				"region":         config.Env("AWS_REGION"),
				"bucket":         config.Env("AWS_BUCKET"),
				"url":            config.Env("AWS_URL"),
				"endpoint":       config.Env("AWS_ENDPOINT"),
				"use_path_style": config.Env("AWS_USE_PATH_STYLE", true),
				// Big files (backups) are streamed by the "s3" adapter
				// (app/services/storage_s3.go); without it they pass through
				// memory once.
				"stream": "s3",
				"via": func() (filesystem.Driver, error) {
					return s3facades.S3("s3")
				},
			},
			// Google Drive through a service account: share one Drive
			// folder with the account's e-mail and set the credentials in
			// Settings › Features › Backup (GDRIVE_* env fallback).
			"gdrive": map[string]any{
				"driver": "custom",
				"stream": "gdrive",
				"via": func() (filesystem.Driver, error) {
					return services.NewGDrive()
				},
			},
		},
	})
}
