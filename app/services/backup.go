package services

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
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
// BACKUP_SCHEDULE or from the admin panel, writes one .tar.gz to the backup
// disk: a dump of the database plus every upload the database refers to,
// read from the uploads disk (storage.go) whatever it is. APP_KEY is never
// in it: without the key the encrypted data of a restored backup (2FA
// secrets, KYC photos, stored keys) cannot be read, so it is kept apart.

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

var backupNamePattern = regexp.MustCompile(`^backup-\d{8}-\d{6}\.tar\.gz$`)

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

// backupManifest is manifest.json inside an archive.
type backupManifest struct {
	Format       int       `json:"format"`
	App          string    `json:"app"`
	CreatedAt    time.Time `json:"created_at"`
	Database     string    `json:"database"`
	DatabaseFile string    `json:"database_file"`
	UploadDisk   string    `json:"upload_disk"`
	Uploads      int       `json:"uploads"`
	Missing      []string  `json:"missing_uploads,omitempty"`
}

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
	name := "backup-" + now.Format("20060102-150405") + ".tar.gz"
	for disk.Exists(BackupFolder + "/" + name) { // two runs within one second
		now = now.Add(time.Second)
		name = "backup-" + now.Format("20060102-150405") + ".tar.gz"
	}
	connection := facades.Config().GetString("database.default")
	dumpName, dumpPath, err := dumpDatabase(connection, work)
	if err != nil {
		return nil, err
	}
	manifest := backupManifest{
		Format: 1, App: facades.Config().GetString("app.name"), CreatedAt: now, Database: connection,
		DatabaseFile: dumpName, UploadDisk: UploadDiskName(),
	}
	archive := filepath.Join(work, name)
	if err := writeBackupArchive(archive, dumpName, dumpPath, &manifest); err != nil {
		return nil, err
	}
	size, err := storeBackup(disk, diskName, BackupFolder+"/"+name, archive)
	if err != nil {
		return nil, err
	}

	result = &BackupResult{Name: name, Size: size, Uploads: manifest.Uploads, Missing: len(manifest.Missing)}
	result.Pruned = r.prune(disk, NewSettingsService().Int(nil, "backup.keep"))

	return result, nil
}

// dumpDatabase writes the database to dir: a plain SQL dump for Postgres
// (pg_dump) and MySQL (mysqldump), a copy of the file for SQLite.
func dumpDatabase(connection, dir string) (string, string, error) {
	cfg := func(key string) string {
		return facades.Config().GetString("database.connections." + connection + "." + key)
	}
	switch connection {
	case "sqlite":
		out := filepath.Join(dir, "database.sqlite")
		if _, err := facades.Orm().Query().Exec("VACUUM INTO ?", out); err != nil {
			return "", "", fmt.Errorf("sqlite backup: %w", err)
		}
		return "database.sqlite", out, nil
	case "postgres":
		out := filepath.Join(dir, "database.sql")
		// --clean --if-exists: the dump restores over an existing schema.
		err := runDumpTool([]string{"pg_dump"}, []string{"PGPASSWORD=" + cfg("password")},
			"--no-owner", "--no-privileges", "--clean", "--if-exists",
			"-h", cfg("host"), "-p", cfg("port"), "-U", cfg("username"), "-f", out, cfg("database"))
		return "database.sql", out, err
	case "mysql":
		out := filepath.Join(dir, "database.sql")
		err := runDumpTool([]string{"mysqldump", "mariadb-dump"}, []string{"MYSQL_PWD=" + cfg("password")},
			"--single-transaction", "--routines", "--triggers", "--no-tablespaces",
			"-h", cfg("host"), "-P", cfg("port"), "-u", cfg("username"), "--result-file="+out, cfg("database"))
		return "database.sql", out, err
	}

	return "", "", fmt.Errorf("backup: unsupported database connection %q", connection)
}

// runDumpTool runs the first of tools found on PATH; its output (never the
// password, which goes through env) is in the error.
func runDumpTool(tools, env []string, args ...string) error {
	tool := ""
	for _, candidate := range tools {
		if found, err := exec.LookPath(candidate); err == nil {
			tool = found
			break
		}
	}
	if tool == "" {
		return fmt.Errorf("backup: %s not found; install the database client tools", tools[0])
	}
	cmd := exec.Command(tool, args...)
	cmd.Env = append(os.Environ(), env...)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("backup: %s: %w: %s", filepath.Base(tool), err, strings.TrimSpace(string(output)))
	}

	return nil
}

// writeBackupArchive writes manifest.json, the dump and uploads/<key> for
// every upload the database refers to.
func writeBackupArchive(path, dumpName, dumpPath string, manifest *backupManifest) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("backup archive: %w", err)
	}
	defer file.Close()
	zipped := gzip.NewWriter(file)
	archive := tar.NewWriter(zipped)

	modTime := manifest.CreatedAt
	add := func(name string, data []byte) error {
		if err := archive.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(data)), ModTime: modTime}); err != nil {
			return err
		}
		_, err := archive.Write(data)
		return err
	}

	dump, err := os.Open(dumpPath)
	if err != nil {
		return fmt.Errorf("backup dump: %w", err)
	}
	defer dump.Close()
	info, err := dump.Stat()
	if err != nil {
		return err
	}
	if err := archive.WriteHeader(&tar.Header{Name: dumpName, Mode: 0o600, Size: info.Size(), ModTime: modTime}); err != nil {
		return err
	}
	if _, err := io.Copy(archive, dump); err != nil {
		return fmt.Errorf("backup dump: %w", err)
	}

	for _, key := range backupUploadKeys() {
		folder, name, _ := strings.Cut(key, "/")
		data, err := getUpload(folder, name)
		if errors.Is(err, errUploadMissing) {
			manifest.Missing = append(manifest.Missing, key)
			continue
		}
		if err != nil {
			return fmt.Errorf("backup upload %s: %w", key, err)
		}
		if err := add("uploads/"+key, data); err != nil {
			return err
		}
		manifest.Uploads++
	}

	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := add("manifest.json", encoded); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return err
	}
	if err := zipped.Close(); err != nil {
		return err
	}

	return file.Close()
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

// storeBackup puts the archive on the disk. A local disk gets it streamed
// to a temp name and renamed (never a half-written archive in the list);
// other drivers take the bytes in one upload.
func storeBackup(disk filesystem.Driver, diskName, key, archive string) (int64, error) {
	info, err := os.Stat(archive)
	if err != nil {
		return 0, err
	}
	if facades.Config().GetString("filesystems.disks."+diskName+".driver") != "local" {
		data, err := os.ReadFile(archive)
		if err != nil {
			return 0, err
		}
		if err := disk.Put(key, string(data)); err != nil {
			return 0, fmt.Errorf("backup upload: %w", err)
		}
		return info.Size(), nil
	}

	target := disk.Path(key)
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return 0, err
	}
	partial := target + ".partial"
	if err := copyFile(archive, partial); err != nil {
		_ = os.Remove(partial)
		return 0, fmt.Errorf("backup copy: %w", err)
	}
	if err := os.Rename(partial, target); err != nil {
		_ = os.Remove(partial)
		return 0, err
	}

	return info.Size(), nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}

	return out.Close()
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

// Locate resolves an archive for download: a local file path, or a short
// lived URL for other drivers.
func (r *BackupService) Locate(name string) (path, url string, err error) {
	diskName := BackupDiskName()
	disk, err := Disk(diskName)
	if err != nil {
		return "", "", err
	}
	key := BackupFolder + "/" + name
	if !backupNamePattern.MatchString(name) || disk.Missing(key) {
		return "", "", ErrBackupNotFound
	}
	if facades.Config().GetString("filesystems.disks."+diskName+".driver") == "local" {
		return disk.Path(key), "", nil
	}
	url, err = disk.TemporaryUrl(key, time.Now().Add(5*time.Minute))

	return "", url, err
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
