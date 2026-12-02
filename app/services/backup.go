package services

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/filesystem"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

// Backups (feature "backup", off by default): `artisan app:backup`, run on
// BACKUP_SCHEDULE or from the admin panel, writes one .zip to the backup
// disk: a dump of the database (backup_db.go) plus every upload the
// database refers to, read from the uploads disk (storage.go) whatever it
// is; `artisan app:restore` puts one back. APP_KEY is never in it: without
// the key the encrypted data of a restored backup (2FA secrets, KYC photos,
// stored keys) cannot be read, so it is kept apart.

// BackupFolder holds the archives on the backup disk.
const BackupFolder = "backups"

const (
	backupLockKey = "backup:running"
	backupLastKey = "backup:last"
	backupLockTTL = 2 * time.Hour
)

var (
	ErrBackupRunning  = errors.New("admin.backups.running")
	ErrBackupNotFound = errors.New("admin.backups.not_found")
)

var backupNamePattern = regexp.MustCompile(`^backup-\d{8}-\d{6}\.zip$`)

// BackupInline runs "Back up now" inside the request instead of in the
// background (tests).
var BackupInline = false

// Backup is one archive on the backup disk.
type Backup struct {
	Name      string
	Size      int64
	CreatedAt time.Time
}

// BackupResult is what one run wrote.
type BackupResult struct {
	Name    string
	Size    int64
	Uploads int // files archived
	Missing int // files the database refers to but the disk does not have
	Pruned  int // older archives deleted (backup.keep)
}

// BackupLast is the outcome of the latest run in this process.
type BackupLast struct {
	At    time.Time `json:"at"`
	Name  string    `json:"name,omitempty"`
	Error string    `json:"error,omitempty"`
}

// backupManifest is manifest.json inside an archive. Database is the driver
// the dump was read from; it restores onto any.
type backupManifest struct {
	Format     int              `json:"format"`
	App        string           `json:"app"`
	CreatedAt  time.Time        `json:"created_at"`
	Database   string           `json:"database"`
	Tables     map[string]int64 `json:"tables"`
	UploadDisk string           `json:"upload_disk"`
	Uploads    int              `json:"uploads"`
	Missing    []string         `json:"missing_uploads,omitempty"`
}

const (
	backupFormat       = 2
	backupManifestName = "manifest.json"
	uploadsFolder      = "uploads/"
)

type BackupService struct{}

func NewBackupService() *BackupService {
	return &BackupService{}
}

// backupZone is app.timezone: archive names and times read the same on
// every server.
func backupZone() *time.Location {
	if zone, err := time.LoadLocation(facades.Config().GetString("app.timezone")); err == nil {
		return zone
	}

	return time.UTC
}

// BackupDisk overrides the backup.disk setting when set (tests).
var BackupDisk = ""

// BackupDiskName is the disk the archives go to.
func BackupDiskName() string {
	if BackupDisk != "" {
		return BackupDisk
	}

	return NewSettingsService().String(nil, "backup.disk")
}

// Run makes a backup now; ErrBackupRunning while another run holds the lock.
func (r *BackupService) Run() (*BackupResult, error) {
	lock := facades.Cache().Lock(backupLockKey, backupLockTTL)
	if !lock.Get() {
		return nil, ErrBackupRunning
	}
	defer lock.Release()

	return r.run()
}

// Start runs a backup in the background (the panel's "Back up now"). The
// lock is taken before returning, so a second click gets ErrBackupRunning.
func (r *BackupService) Start() error {
	lock := facades.Cache().Lock(backupLockKey, backupLockTTL)
	if !lock.Get() {
		return ErrBackupRunning
	}
	work := func() {
		defer lock.Release()
		if _, err := r.run(); err != nil {
			facades.Log().Error(fmt.Sprintf("backup: %v", err))
		}
	}
	if BackupInline {
		work()
	} else {
		go work()
	}

	return nil
}

// Running reports whether a run holds the lock.
func (r *BackupService) Running() bool {
	lock := facades.Cache().Lock(backupLockKey, backupLockTTL)
	if lock.Get() {
		lock.Release()
		return false
	}

	return true
}

// Last is the outcome of the latest run, nil if none since the start.
func (r *BackupService) Last() *BackupLast {
	var last BackupLast
	if raw := facades.Cache().GetString(backupLastKey); raw == "" || json.Unmarshal([]byte(raw), &last) != nil {
		return nil
	}

	return &last
}

func (r *BackupService) run() (result *BackupResult, err error) {
	defer func() {
		last := BackupLast{At: time.Now().In(backupZone())}
		if err != nil {
			last.Error = err.Error()
		} else {
			last.Name = result.Name
		}
		if raw, merr := json.Marshal(last); merr == nil {
			_ = facades.Cache().Forever(backupLastKey, string(raw))
		}
	}()

	diskName := BackupDiskName()
	disk, err := Disk(diskName)
	if err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp("", "backup-*")
	if err != nil {
		return nil, fmt.Errorf("backup work dir: %w", err)
	}
	defer os.RemoveAll(work)

	now := time.Now().In(backupZone())
	name := "backup-" + now.Format("20060102-150405") + ".zip"
	for disk.Exists(BackupFolder + "/" + name) { // two runs within one second
		now = now.Add(time.Second)
		name = "backup-" + now.Format("20060102-150405") + ".zip"
	}
	manifest := backupManifest{
		Format: backupFormat, App: facades.Config().GetString("app.name"), CreatedAt: now,
		Database: facades.Orm().Query().Driver(), UploadDisk: UploadDiskName(),
	}
	archive := filepath.Join(work, name)
	if err := writeBackupArchive(archive, &manifest); err != nil {
		return nil, err
	}
	info, err := os.Stat(archive)
	if err != nil {
		return nil, err
	}
	size := info.Size()
	if err := putFileStream(diskName, BackupFolder+"/"+name, archive); err != nil {
		return nil, fmt.Errorf("backup store: %w", err)
	}

	result = &BackupResult{Name: name, Size: size, Uploads: manifest.Uploads, Missing: len(manifest.Missing)}
	result.Pruned = r.prune(disk, NewSettingsService().Int(nil, "backup.keep"))

	return result, nil
}

// writeBackupArchive writes the database dump, uploads/<key> for every
// upload the database refers to, and manifest.json.
func writeBackupArchive(path string, manifest *backupManifest) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("backup archive: %w", err)
	}
	defer file.Close()
	archive := zip.NewWriter(file)

	if manifest.Tables, err = dumpDatabase(archive); err != nil {
		return err
	}
	uploads := UploadDiskName()
	for _, key := range backupUploadKeys() {
		if err := addUpload(archive, uploads, key, manifest.CreatedAt); errors.Is(err, errUploadMissing) {
			manifest.Missing = append(manifest.Missing, key)
			continue
		} else if err != nil {
			return fmt.Errorf("backup upload %s: %w", key, err)
		}
		manifest.Uploads++
	}

	entry, err := archive.Create(backupManifestName)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(entry)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(manifest); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return err
	}

	return file.Close()
}

// addUpload streams one upload into the archive as uploads/<key>, stored
// as is (images are compressed already).
func addUpload(archive *zip.Writer, diskName, key string, modTime time.Time) error {
	stream, _, err := openStream(diskName, key)
	if err != nil {
		return err
	}
	defer stream.Close()
	entry, err := archive.CreateHeader(&zip.FileHeader{Name: uploadsFolder + key, Method: zip.Store, Modified: modTime})
	if err != nil {
		return err
	}
	_, err = io.Copy(entry, stream)

	return err
}

var newsImageRef = regexp.MustCompile(regexp.QuoteMeta(NewsImagePath) + `([a-f0-9]{32}\.(?:png|jpg|webp))`)

// backupUploadKeys lists the uploads the database refers to (the bucket is
// not listed: S3 listings are paged and would also pick up strays).
func backupUploadKeys() []string {
	seen := map[string]bool{}
	keys := []string{}
	add := func(folder, name string) {
		if name == "" {
			return
		}
		if key := UploadKey(folder, name); !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}

	var kyc []struct{ DocumentFile, SelfieFile string }
	_ = facades.Orm().Query().Table("kyc_submissions").Select("document_file", "selfie_file").Scan(&kyc)
	for _, row := range kyc {
		add(KYCFolder, row.DocumentFile)
		add(KYCFolder, row.SelfieFile)
	}
	var banners []models.Banner
	_ = facades.Orm().Query().Select("image_file").Get(&banners)
	for _, row := range banners {
		add(BannerFolder, row.ImageFile)
	}
	var news []struct{ Body string }
	_ = facades.Orm().Query().Table("news").Select("body").Where("format", NewsFormatHTML).Scan(&news)
	for _, row := range news {
		for _, match := range newsImageRef.FindAllStringSubmatch(row.Body, -1) {
			add(NewsImageFolder, match[1])
		}
	}
	sort.Strings(keys)

	return keys
}

// List is every archive on the backup disk, newest first.
func (r *BackupService) List() ([]Backup, error) {
	disk, err := Disk(BackupDiskName())
	if err != nil {
		return nil, err
	}

	return listBackups(disk)
}

func listBackups(disk filesystem.Driver) ([]Backup, error) {
	files, err := disk.Files(BackupFolder)
	if err != nil {
		if disk.Missing(BackupFolder) { // local disk, no backup yet
			return []Backup{}, nil
		}
		return nil, fmt.Errorf("list backups: %w", err)
	}
	backups := []Backup{}
	for _, file := range files {
		name := filepath.Base(file)
		if !backupNamePattern.MatchString(name) {
			continue
		}
		created, _ := time.ParseInLocation("20060102-150405", name[len("backup-"):len("backup-")+15], backupZone())
		size, _ := disk.Size(BackupFolder + "/" + name)
		backups = append(backups, Backup{Name: name, Size: size, CreatedAt: created})
	}
	sort.Slice(backups, func(i, j int) bool { return backups[i].Name > backups[j].Name })

	return backups, nil
}

// prune keeps the newest keep archives and returns how many it deleted.
func (r *BackupService) prune(disk filesystem.Driver, keep int) int {
	backups, err := listBackups(disk)
	if err != nil || keep < 1 || len(backups) <= keep {
		return 0
	}
	pruned := 0
	for _, old := range backups[keep:] {
		if err := disk.Delete(BackupFolder + "/" + old.Name); err != nil {
			facades.Log().Error(fmt.Sprintf("prune backup %s: %v", old.Name, err))
			continue
		}
		pruned++
	}

	return pruned
}

// Locate resolves an archive for download to a short-lived URL; "" for a
// local disk or one without URLs (read it with Open).
func (r *BackupService) Locate(name string) (string, error) {
	diskName := BackupDiskName()
	disk, err := Disk(diskName)
	if err != nil {
		return "", err
	}
	key := BackupFolder + "/" + name
	if !backupNamePattern.MatchString(name) || disk.Missing(key) {
		return "", ErrBackupNotFound
	}
	if diskConfig(diskName, "driver") == "local" {
		return "", nil
	}
	if url, err := disk.TemporaryUrl(key, time.Now().Add(5*time.Minute)); err == nil {
		return url, nil
	}

	return "", nil
}

// Open reads an archive from the backup disk.
func (r *BackupService) Open(name string) (io.ReadCloser, int64, error) {
	if !backupNamePattern.MatchString(name) {
		return nil, 0, ErrBackupNotFound
	}
	stream, size, err := openStream(BackupDiskName(), BackupFolder+"/"+name)
	if errors.Is(err, errUploadMissing) {
		return nil, 0, ErrBackupNotFound
	}

	return stream, size, err
}

// RestoreResult is what one restore put back.
type RestoreResult struct {
	CreatedAt time.Time
	Database  string // driver the backup was taken on
	Tables    map[string]int64
	Uploads   int
}

// Fetch copies an archive from the backup disk into dir and returns its
// path (a restore reads the zip from a local file).
func (r *BackupService) Fetch(name, dir string) (string, error) {
	stream, _, err := r.Open(name)
	if err != nil {
		return "", err
	}
	defer stream.Close()
	path := filepath.Join(dir, name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(file, stream); err != nil {
		_ = file.Close()
		return "", err
	}

	return path, file.Close()
}

// Restore replaces the database rows and the uploads with the archive at
// path; the schema must be migrated first (app:restore does it). The rows
// go in one transaction; the uploads after it, onto the uploads disk.
func (r *BackupService) Restore(path string) (*RestoreResult, error) {
	lock := facades.Cache().Lock(backupLockKey, backupLockTTL)
	if !lock.Get() {
		return nil, ErrBackupRunning
	}
	defer lock.Release()

	archive, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open backup: %w", err)
	}
	defer archive.Close()
	manifest, err := readManifest(&archive.Reader)
	if err != nil {
		return nil, err
	}
	tables, err := restoreDatabase(&archive.Reader)
	if err != nil {
		return nil, err
	}
	result := &RestoreResult{CreatedAt: manifest.CreatedAt, Database: manifest.Database, Tables: tables}
	if result.Uploads, err = restoreUploads(&archive.Reader); err != nil {
		return result, err
	}
	ForgetSettingsCache()
	_ = facades.Cache().Flush()

	return result, nil
}

func readManifest(archive *zip.Reader) (*backupManifest, error) {
	entry, err := archive.Open(backupManifestName)
	if err != nil {
		return nil, errors.New("not a backup archive: no manifest.json")
	}
	defer entry.Close()
	var manifest backupManifest
	if err := json.NewDecoder(entry).Decode(&manifest); err != nil {
		return nil, fmt.Errorf("manifest.json: %w", err)
	}
	if manifest.Format != backupFormat {
		return nil, fmt.Errorf("backup format %d is not supported (this version reads %d)", manifest.Format, backupFormat)
	}

	return &manifest, nil
}

// restoreUploads writes uploads/<key> back to the uploads disk, one file at
// a time through a temp file (S3 parts are read from it).
func restoreUploads(archive *zip.Reader) (int, error) {
	diskName := UploadDiskName()
	work, err := os.MkdirTemp("", "restore-*")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(work)

	count := 0
	for _, file := range archive.File {
		key, ok := strings.CutPrefix(file.Name, uploadsFolder)
		if !ok || file.FileInfo().IsDir() {
			continue
		}
		folder, name, _ := strings.Cut(key, "/")
		if folder != KYCFolder && folder != BannerFolder && folder != NewsImageFolder || UploadKey(folder, name) != key {
			return count, fmt.Errorf("unexpected file in backup: %s", file.Name)
		}
		if err := restoreUpload(file, diskName, key, filepath.Join(work, "upload")); err != nil {
			return count, fmt.Errorf("restore %s: %w", key, err)
		}
		count++
	}

	return count, nil
}

func restoreUpload(file *zip.File, diskName, key, temp string) error {
	reader, err := file.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	out, err := os.OpenFile(temp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, reader); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}

	return putFileStream(diskName, key, temp)
}

// Delete removes one archive.
func (r *BackupService) Delete(name string) error {
	disk, err := Disk(BackupDiskName())
	if err != nil {
		return err
	}
	key := BackupFolder + "/" + name
	if !backupNamePattern.MatchString(name) || disk.Missing(key) {
		return ErrBackupNotFound
	}

	return disk.Delete(key)
}
