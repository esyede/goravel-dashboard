package services

import (
	"errors"
	"fmt"
	"path"

	"github.com/goravel/framework/contracts/filesystem"
	"github.com/goravel/framework/facades"
)

// Uploads (KYC photos, banner images, news images) live on one filesystem
// disk: FILESYSTEM_DISK (config/filesystems.go), "local" (storage/app) by
// default or "s3" (any S3-compatible service). Keys are relative to the
// disk root, so files written under storage/app before keep working.

// UploadDisk names the uploads disk; empty means filesystems.default.
var UploadDisk = ""

// Upload folders on the disk.
const (
	KYCFolder       = "kyc"
	BannerFolder    = "banners"
	NewsImageFolder = "news-images"
)

var errUploadMissing = errors.New("upload missing")

// UploadDiskName is the disk uploads go to.
func UploadDiskName() string {
	if UploadDisk != "" {
		return UploadDisk
	}

	return facades.Config().GetString("filesystems.default", "local")
}

// freshDisks are built from the settings on every use instead of through
// the storage facade, which keeps a disk for the life of the process.
var freshDisks = map[string]struct {
	open   func() (filesystem.Driver, error)
	stream func() (StreamDisk, error)
}{
	BackupS3Disk: {newBackupS3, newBackupS3Stream},
}

// Disk opens a filesystem disk; a misconfigured disk is an error, not a
// panic.
func Disk(name string) (driver filesystem.Driver, err error) {
	if fresh, ok := freshDisks[name]; ok {
		if driver, err = fresh.open(); err != nil {
			return nil, fmt.Errorf("disk %q: %w", name, err)
		}
		return driver, nil
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			driver, err = nil, fmt.Errorf("disk %q: %v", name, recovered)
		}
	}()

	return facades.Storage().Disk(name), nil
}

// UploadKey is a stored file's key on the uploads disk. Only the base of
// name is kept: a key never leaves its folder.
func UploadKey(folder, name string) string {
	return folder + "/" + path.Base("/"+name)
}

func putUpload(folder, name string, data []byte) error {
	disk, err := Disk(UploadDiskName())
	if err != nil {
		return err
	}

	return disk.Put(UploadKey(folder, name), string(data))
}

// getUpload reads a stored file; errUploadMissing if it is not there.
func getUpload(folder, name string) ([]byte, error) {
	disk, err := Disk(UploadDiskName())
	if err != nil {
		return nil, err
	}
	key := UploadKey(folder, name)
	data, err := disk.GetBytes(key)
	if err != nil && disk.Missing(key) {
		return nil, errUploadMissing
	}

	return data, err
}

func deleteUpload(folder, name, what string) {
	if name == "" {
		return
	}
	disk, err := Disk(UploadDiskName())
	if err == nil {
		key := UploadKey(folder, name)
		if err = disk.Delete(key); err != nil && disk.Missing(key) {
			err = nil
		}
	}
	if err != nil {
		facades.Log().Error(fmt.Sprintf("remove %s: %v", what, err))
	}
}
