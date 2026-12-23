package services

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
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

	contractsdb "github.com/goravel/framework/contracts/database/db"
	"github.com/goravel/framework/contracts/filesystem"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

// Backups (feature "backup", off by default): `artisan app:backup`, run on
// BACKUP_SCHEDULE or from the admin panel, writes one .zip to the backup
// disk: a dump of the database (backup_db.go) and a manifest naming every
// upload the database refers to. Uploads are incremental: each file is
// stored once on the backup disk as blobs/<sha256 of its content>, so a run
// only sends the files no kept backup has yet. Next to each archive,
// backup-….json lists the blobs it needs; it is written before any blob
// goes up, so every blob is listed somewhere and a blob no kept archive
// lists is deleted (prune, delete). A download rebuilds a self-contained
// zip with the uploads inside; `artisan app:restore` takes either.
// The archive is stored sealed with a key derived from APP_KEY
// (backup_crypt.go): the disk alone neither reads nor forges a backup.
// APP_KEY is never in it: without the key neither the archive nor the
// encrypted data of a restored backup (2FA secrets, KYC photos, stored
// keys) can be read, so it is kept apart.

// BackupFolder holds the archives on the backup disk, BackupBlobFolder the
// uploads they share.
const (
	BackupFolder     = "backups"
	BackupBlobFolder = BackupFolder + "/blobs"
)

const (
	backupLockKey = "backup:running"
	backupLastKey = "backup:last"
	backupLockTTL = 30 * time.Minute
)

var (
	ErrBackupRunning  = errors.New("admin.backups.running")
	ErrBackupNotFound = errors.New("admin.backups.not_found")
)

var (
	backupNamePattern  = regexp.MustCompile(`^backup-\d{8}-\d{6}\.zip$`)
	backupIndexPattern = regexp.MustCompile(`^backup-\d{8}-\d{6}\.json$`)
	blobNamePattern    = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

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
	Uploads int // files in the backup
	Stored  int // of them, files sent this run (the others were stored already)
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
// the dump was read from. Files maps each upload key to its blob (format
// 3, and 4: the same zip, stored sealed); a format 2 archive carries the
// uploads inside instead.
type backupManifest struct {
	Format     int               `json:"format"`
	App        string            `json:"app"`
	CreatedAt  time.Time         `json:"created_at"`
	Database   string            `json:"database"`
	Tables     map[string]int64  `json:"tables"`
	UploadDisk string            `json:"upload_disk"`
	Uploads    int               `json:"uploads"`
	Files      map[string]string `json:"files,omitempty"`
	Missing    []string          `json:"missing_uploads,omitempty"`
}

// backupIndex is backup-….json beside an archive: the blobs it needs.
type backupIndex struct {
	Files map[string]string `json:"files"`
}

const (
	backupFormat       = 4
	backupManifestName = "manifest.json"
	uploadsFolder      = "uploads/"
)

func blobKey(hash string) string {
	return BackupBlobFolder + "/" + hash
}

func indexKey(archive string) string {
	return BackupFolder + "/" + strings.TrimSuffix(archive, ".zip") + ".json"
}

type BackupService struct{}

func NewBackupService() *BackupService {
	return &BackupService{}
}

// backupZone is app.timezone (UTC): archive names read the same on every
// server and stay put when the display timezone changes; pages convert.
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

// backupStorage is the disk behind BackupDiskName: "s3" is the bucket of
// the Backup settings, not the uploads one.
func backupStorage() string {
	if name := BackupDiskName(); name != "s3" {
		return name
	}

	return BackupS3Disk
}

// backupLock is shared by every instance (a database lock): a run, a
// restore and an archive deletion never overlap, even when each instance has
// its own memory cache. An overlap let one's cleanup delete the files of a
// run still uploading (its index is written before its archive).
func backupLock() *DBLock {
	return NewDBLock(backupLockKey, backupLockTTL)
}

// Run makes a backup now; ErrBackupRunning while another run holds the lock.
func (r *BackupService) Run() (*BackupResult, error) {
	lock := backupLock()
	if !lock.Get() {
		return nil, ErrBackupRunning
	}
	defer lock.Release()
	defer lock.KeepAlive()()

	return r.run()
}

// Start runs a backup in the background (the panel's "Back up now"). The
// lock is taken before returning, so a second click gets ErrBackupRunning.
func (r *BackupService) Start() error {
	lock := backupLock()
	if !lock.Get() {
		return ErrBackupRunning
	}
	work := func() {
		defer lock.Release()
		defer lock.KeepAlive()()
		// Outside any request, so no recover middleware: a panic here would
		// take the whole server down.
		defer func() {
			if v := recover(); v != nil {
				facades.Log().Error(fmt.Sprintf("backup panic: %v", v))
			}
		}()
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
	return DBLockHeld(backupLockKey)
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
	startedAt := time.Now().Unix()
	defer func() {
		if recovered := recover(); recovered != nil {
			if healthErr := recordBackupHealth(startedAt, nil); healthErr != nil {
				facades.Log().Error("backup health update: " + healthErr.Error())
			}
			panic(recovered)
		}
		if err != nil {
			result = nil
		}
		if healthErr := recordBackupHealth(startedAt, result); healthErr != nil {
			facades.Log().Error("backup health update: " + healthErr.Error())
			if err == nil {
				err = healthErr
			}
		}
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

	diskName := backupStorage()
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
	// An index whose archive is missing belongs to a run that stopped part
	// way: its blobs may never have been uploaded.
	indexes, archives, err := readBackupIndexes(disk)
	if err != nil {
		return nil, err
	}
	stored := map[string]bool{}
	for archiveName, index := range indexes {
		if !archives[archiveName] {
			continue
		}
		for _, hash := range index.Files {
			stored[hash] = true
		}
	}
	index, _ := json.Marshal(backupIndex{Files: manifest.Files})
	if err := disk.Put(indexKey(name), string(index)); err != nil {
		return nil, fmt.Errorf("backup index: %w", err)
	}
	defer func() {
		if err != nil { // the index of a failed run lists blobs no archive needs
			r.collect(disk)
		}
	}()
	sent, err := storeBlobs(diskName, disk, manifest.UploadDisk, manifest.Files, stored, work)
	if err != nil {
		return nil, err
	}

	sealed, err := sealBackupFile(archive)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(sealed)
	if err != nil {
		return nil, err
	}
	size := info.Size()
	if err := putFileStream(diskName, BackupFolder+"/"+name, sealed); err != nil {
		return nil, fmt.Errorf("backup store: %w", err)
	}

	result = &BackupResult{Name: name, Size: size, Uploads: manifest.Uploads, Stored: sent, Missing: len(manifest.Missing)}
	result.Pruned = r.prune(disk, NewSettingsService().Int(nil, "backup.keep"))

	return result, nil
}

// hashUploads reads every upload the database refers to once, for the
// sha256 of its content; a file the disk lost is listed as missing.
func hashUploads(diskName string, keys []string) (map[string]string, []string, error) {
	files := map[string]string{}
	var missing []string
	for _, key := range keys {
		hash, err := hashUpload(diskName, key)
		if errors.Is(err, errUploadMissing) {
			missing = append(missing, key)
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("backup upload %s: %w", key, err)
		}
		files[key] = hash
	}

	return files, missing, nil
}

func hashUpload(diskName, key string) (string, error) {
	stream, _, err := openStream(diskName, key)
	if err != nil {
		return "", err
	}
	defer stream.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, stream); err != nil {
		return "", err
	}

	return hex.EncodeToString(sum.Sum(nil)), nil
}

// storeBlobs sends the uploads whose content the backup disk lacks (one
// blob per content) and returns how many it sent. A file read again must
// still match its hash (it changed in between otherwise).
func storeBlobs(diskName string, disk filesystem.Driver, uploads string, files map[string]string, stored map[string]bool, work string) (int, error) {
	sent := 0
	temp := filepath.Join(work, "blob")
	for _, key := range sortedKeys(files) {
		hash := files[key]
		if stored[hash] || disk.Exists(blobKey(hash)) {
			stored[hash] = true
			continue
		}
		stream, _, err := openStream(uploads, key)
		if err != nil {
			return sent, fmt.Errorf("backup upload %s: %w", key, err)
		}
		got, err := copyHashed(stream, temp)
		_ = stream.Close()
		if err != nil {
			return sent, fmt.Errorf("backup upload %s: %w", key, err)
		}
		if got != hash {
			return sent, fmt.Errorf("backup upload %s changed while the backup ran", key)
		}
		if err := putFileStream(diskName, blobKey(hash), temp); err != nil {
			return sent, fmt.Errorf("backup store %s: %w", key, err)
		}
		stored[hash] = true
		sent++
	}

	return sent, nil
}

// copyHashed writes reader to the file at path and returns the content's
// sha256.
func copyHashed(reader io.Reader, path string) (string, error) {
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, sum), reader); err != nil {
		_ = out.Close()
		return "", err
	}

	return hex.EncodeToString(sum.Sum(nil)), out.Close()
}

// writeBackupArchive writes the database dump and manifest.json, with the
// uploads the dumped rows refer to hashed into the manifest.
func writeBackupArchive(path string, manifest *backupManifest) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("backup archive: %w", err)
	}
	defer file.Close()
	archive := zip.NewWriter(file)

	tables, keys, err := dumpSnapshot(archive)
	if err != nil {
		return err
	}
	manifest.Tables = tables
	if manifest.Files, manifest.Missing, err = hashUploads(manifest.UploadDisk, keys); err != nil {
		return err
	}
	manifest.Uploads = len(manifest.Files)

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

var newsImageRef = regexp.MustCompile(regexp.QuoteMeta(NewsImagePath) + `([a-f0-9]{32}\.(?:png|jpg|webp))`)

// backupUploadKeys lists the uploads the database refers to (the bucket is
// not listed: S3 listings are paged and would also pick up strays).
func backupUploadKeys(tx contractsdb.Tx) ([]string, error) {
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
	if err := tx.Table("kyc_submissions").Select("document_file", "selfie_file").Get(&kyc); err != nil {
		return nil, fmt.Errorf("list kyc uploads: %w", err)
	}
	for _, row := range kyc {
		add(KYCFolder, row.DocumentFile)
		add(KYCFolder, row.SelfieFile)
	}
	var banners []struct{ ImageFile string }
	if err := tx.Table("banners").Select("image_file").Get(&banners); err != nil {
		return nil, fmt.Errorf("list banner uploads: %w", err)
	}
	for _, row := range banners {
		add(BannerFolder, row.ImageFile)
	}
	var news []struct{ Body string }
	if err := tx.Table("news").Select("body").Where("format", NewsFormatHTML).Get(&news); err != nil {
		return nil, fmt.Errorf("list news uploads: %w", err)
	}
	for _, row := range news {
		for _, match := range newsImageRef.FindAllStringSubmatch(row.Body, -1) {
			add(NewsImageFolder, match[1])
		}
	}
	sort.Strings(keys)

	return keys, nil
}

// List is every archive on the backup disk, newest first.
func (r *BackupService) List() ([]Backup, error) {
	disk, err := Disk(backupStorage())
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

// prune keeps the newest keep archives and returns how many it deleted;
// the blobs only they needed go with them.
func (r *BackupService) prune(disk filesystem.Driver, keep int) int {
	backups, err := listBackups(disk)
	pruned := 0
	if err == nil && keep >= 1 && len(backups) > keep {
		for _, old := range backups[keep:] {
			if err := disk.Delete(BackupFolder + "/" + old.Name); err != nil {
				facades.Log().Error(fmt.Sprintf("prune backup %s: %v", old.Name, err))
				continue
			}
			pruned++
		}
	}
	r.collect(disk)

	return pruned
}

// readBackupIndexes reads every backup-….json (by archive name) and which
// archives exist.
func readBackupIndexes(disk filesystem.Driver) (map[string]backupIndex, map[string]bool, error) {
	indexes, archives := map[string]backupIndex{}, map[string]bool{}
	files, err := disk.Files(BackupFolder)
	if err != nil {
		if disk.Missing(BackupFolder) {
			return indexes, archives, nil
		}
		return nil, nil, fmt.Errorf("list backups: %w", err)
	}
	for _, file := range files {
		name := filepath.Base(file)
		if backupNamePattern.MatchString(name) {
			archives[name] = true
		}
		if !backupIndexPattern.MatchString(name) {
			continue
		}
		raw, err := disk.Get(BackupFolder + "/" + name)
		if err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", name, err)
		}
		var index backupIndex
		if err := json.Unmarshal([]byte(raw), &index); err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", name, err)
		}
		indexes[strings.TrimSuffix(name, ".json")+".zip"] = index
	}

	return indexes, archives, nil
}

// collect deletes the index of every archive that is gone (pruned,
// deleted, or a run that failed) with the blobs no kept archive needs.
func (r *BackupService) collect(disk filesystem.Driver) {
	indexes, archives, err := readBackupIndexes(disk)
	if err != nil {
		facades.Log().Error(fmt.Sprintf("backup cleanup: %v", err))
		return
	}
	needed := map[string]bool{}
	for name, index := range indexes {
		if archives[name] {
			for _, hash := range index.Files {
				needed[hash] = true
			}
		}
	}
	for name, index := range indexes {
		if archives[name] {
			continue
		}
		clean := true
		for _, hash := range index.Files {
			if needed[hash] || !blobNamePattern.MatchString(hash) {
				continue
			}
			if err := disk.Delete(blobKey(hash)); err != nil && !disk.Missing(blobKey(hash)) {
				facades.Log().Error(fmt.Sprintf("backup cleanup %s: %v", hash, err))
				clean = false
			}
		}
		if clean { // else kept, to retry its blobs next time
			if err := disk.Delete(indexKey(name)); err != nil {
				facades.Log().Error(fmt.Sprintf("backup cleanup %s: %v", name, err))
			}
		}
	}
}

// Has reports ErrBackupNotFound unless the archive is on the backup disk.
func (r *BackupService) Has(name string) error {
	disk, err := Disk(backupStorage())
	if err != nil {
		return err
	}
	if !backupNamePattern.MatchString(name) || disk.Missing(BackupFolder+"/"+name) {
		return ErrBackupNotFound
	}

	return nil
}

// Export writes a self-contained plain copy of an archive to w: its
// entries plus uploads/<key> for every blob it needs (what a download gets;
// it restores without the backup disk). The archive is opened into a temp
// file first, so nothing reaches w unless it authenticates.
func (r *BackupService) Export(name string, w io.Writer) error {
	work, err := os.MkdirTemp("", "backup-export-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	sealed, err := r.Fetch(name, work)
	if err != nil {
		return err
	}
	path, err := r.Unseal(sealed, work, true)
	if err != nil {
		return err
	}
	source, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("open backup: %w", err)
	}
	defer source.Close()
	manifest, err := readManifest(&source.Reader)
	if err != nil {
		return err
	}

	out := zip.NewWriter(w)
	for _, file := range source.File {
		if err := out.Copy(file); err != nil {
			return err
		}
	}
	diskName := backupStorage()
	for _, key := range sortedKeys(manifest.Files) {
		if err := exportBlob(out, diskName, key, manifest.Files[key], manifest.CreatedAt); err != nil {
			return fmt.Errorf("export %s: %w", key, err)
		}
	}

	return out.Close()
}

// exportBlob adds one blob as uploads/<key>, stored as is (images are
// compressed already).
func exportBlob(out *zip.Writer, diskName, key, hash string, modTime time.Time) error {
	stream, _, err := openStream(diskName, blobKey(hash))
	if err != nil {
		return err
	}
	defer stream.Close()
	entry, err := out.CreateHeader(&zip.FileHeader{Name: uploadsFolder + key, Method: zip.Store, Modified: modTime})
	if err != nil {
		return err
	}
	_, err = io.Copy(entry, stream)

	return err
}

func sortedKeys(files map[string]string) []string {
	keys := make([]string, 0, len(files))
	for key := range files {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	return keys
}

// Open reads an archive from the backup disk.
func (r *BackupService) Open(name string) (io.ReadCloser, int64, error) {
	if !backupNamePattern.MatchString(name) {
		return nil, 0, ErrBackupNotFound
	}
	stream, size, err := openStream(backupStorage(), BackupFolder+"/"+name)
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

// Fetch copies an archive, as stored, from the backup disk into dir and
// returns its path (Unseal then opens it).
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
// path; the schema must be migrated first (app:restore does it). The whole
// archive is opened and authenticated (Unseal) before any row is touched; a
// plain zip only goes in when allowPlain. The rows go in one transaction;
// the uploads after it, onto the uploads disk.
func (r *BackupService) Restore(path string, allowPlain bool) (*RestoreResult, error) {
	lock := backupLock()
	if !lock.Get() {
		return nil, ErrBackupRunning
	}
	defer lock.Release()
	defer lock.KeepAlive()()

	work, err := os.MkdirTemp("", "restore-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	if path, err = r.Unseal(path, work, allowPlain); err != nil {
		return nil, err
	}
	archive, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open backup: %w", err)
	}
	defer archive.Close()
	manifest, err := readManifest(&archive.Reader)
	if err != nil {
		return nil, err
	}
	if len(manifest.Missing) != 0 {
		return nil, errors.New("backup lists missing uploads; restore a complete archive")
	}
	// Everything the uploads need is fetched and checked before the database
	// is replaced, so a missing or damaged copy stops the restore while
	// nothing has changed yet.
	var uploads []stagedUpload
	if len(manifest.Files) > 0 && !carriesUploads(&archive.Reader) {
		uploads, err = fetchBlobs(manifest.Files, work)
	} else {
		uploads, err = extractUploads(&archive.Reader, work)
	}
	if err != nil {
		return nil, err
	}
	diskName := UploadDiskName()
	staged := make(map[string]bool, len(uploads))
	var absent []stagedUpload
	for _, upload := range uploads {
		expected, listed := manifest.Files[upload.key]
		if staged[upload.key] || (len(manifest.Files) != 0 && !listed) {
			return nil, fmt.Errorf("restore %s: unexpected or duplicate upload", upload.key)
		}
		staged[upload.key] = true
		missing, err := checkUpload(diskName, upload, expected)
		if err != nil {
			return nil, fmt.Errorf("restore %s: %w", upload.key, err)
		}
		if missing {
			absent = append(absent, upload)
		}
	}
	for key := range manifest.Files {
		if !staged[key] {
			return nil, fmt.Errorf("restore %s: upload listed in manifest is missing", key)
		}
	}
	// Only now, with every upload checked, is anything written.
	for _, upload := range absent {
		if err := putFileStream(diskName, upload.key, upload.path); err != nil {
			return nil, fmt.Errorf("restore %s: %w", upload.key, err)
		}
	}
	tables, err := restoreDatabase(&archive.Reader)
	if err != nil {
		return nil, err
	}
	result := &RestoreResult{CreatedAt: manifest.CreatedAt, Database: manifest.Database, Tables: tables, Uploads: len(uploads)}
	removeUnreferencedUploads(diskName)
	ForgetSettingsCache()
	if !facades.Cache().Flush() {
		return result, errors.New("database and uploads restored; cache flush failed")
	}

	return result, nil
}

const RestoreSessionEpoch = "security.restore_session_epoch"

func CurrentRestoreSessionEpoch() (string, error) {
	var setting models.Setting
	if err := facades.Orm().Query().Where("key", RestoreSessionEpoch).First(&setting); err != nil {
		return "", err
	}
	if setting.ID == 0 {
		return "", nil
	}
	var epoch string
	err := json.Unmarshal([]byte(setting.Value), &epoch)
	return epoch, err
}

// checkUpload compares a staged upload with the manifest and the target disk,
// and reports whether the target lacks it.
func checkUpload(diskName string, upload stagedUpload, expected string) (missing bool, err error) {
	file, err := os.Open(upload.path)
	if err != nil {
		return false, err
	}
	defer file.Close()
	staged := sha256.New()
	if _, err := io.Copy(staged, file); err != nil {
		return false, err
	}
	digest := hex.EncodeToString(staged.Sum(nil))
	if expected != "" && digest != expected {
		return false, errors.New("upload does not match the manifest")
	}
	hash, err := hashUpload(diskName, upload.key)
	if errors.Is(err, errUploadMissing) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if digest != hash {
		return false, errors.New("upload conflicts with the target; use isolated upload storage")
	}
	return false, nil
}

// removeUnreferencedUploads deletes the uploads no restored row refers to:
// added after the backup, they belong to rows the restore removed (KYC
// documents among them must not outlive their rows). The restore itself
// is done, so a failure here is only logged.
func removeUnreferencedUploads(diskName string) {
	tx, err := facades.DB().BeginTransaction()
	if err != nil {
		facades.Log().Error("restore cleanup: " + err.Error())
		return
	}
	keys, err := backupUploadKeys(tx)
	_ = tx.Commit()
	if err != nil {
		facades.Log().Error("restore cleanup: " + err.Error())
		return
	}
	keep := map[string]bool{}
	for _, key := range keys {
		keep[key] = true
	}
	disk, err := Disk(diskName)
	if err != nil {
		facades.Log().Error("restore cleanup: " + err.Error())
		return
	}
	for _, folder := range []string{KYCFolder, BannerFolder, NewsImageFolder} {
		names, err := disk.Files(folder)
		if err != nil {
			continue // no such folder yet
		}
		for _, name := range names {
			key := UploadKey(folder, filepath.Base(name))
			if validUploadKey(key) && !keep[key] {
				if err := disk.Delete(key); err != nil {
					facades.Log().Error("restore cleanup " + key + ": " + err.Error())
				}
			}
		}
	}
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
	if manifest.Format < 2 || manifest.Format > backupFormat {
		return nil, fmt.Errorf("backup format %d is not supported (this version reads 2 to %d)", manifest.Format, backupFormat)
	}
	for key, hash := range manifest.Files {
		if !validUploadKey(key) || !blobNamePattern.MatchString(hash) {
			return nil, fmt.Errorf("unexpected file in backup: %s", key)
		}
	}

	return &manifest, nil
}

// validUploadKey: a key the uploads disk could hold (no path tricks).
func validUploadKey(key string) bool {
	folder, name, _ := strings.Cut(key, "/")

	return (folder == KYCFolder || folder == BannerFolder || folder == NewsImageFolder) && UploadKey(folder, name) == key
}

// carriesUploads: the archive has the uploads inside (a download, or a
// format 2 backup).
func carriesUploads(archive *zip.Reader) bool {
	for _, file := range archive.File {
		if strings.HasPrefix(file.Name, uploadsFolder) {
			return true
		}
	}

	return false
}

// stagedUpload is an upload checked and copied into the work dir, waiting
// for the database restore.
type stagedUpload struct{ key, path string }

// fetchBlobs copies each blob the archive needs from the backup disk into
// work, checking its content against its hash.
func fetchBlobs(files map[string]string, work string) ([]stagedUpload, error) {
	disk, err := Disk(backupStorage())
	if err != nil {
		return nil, err
	}
	staged := []stagedUpload{}
	for i, key := range sortedKeys(files) {
		if !disk.Exists(blobKey(files[key])) {
			return nil, fmt.Errorf("backup disk %q lacks %s (restore the downloaded zip instead)", BackupDiskName(), key)
		}
		stream, _, err := openStream(backupStorage(), blobKey(files[key]))
		if err != nil {
			return nil, fmt.Errorf("restore %s: %w", key, err)
		}
		path := filepath.Join(work, fmt.Sprintf("blob-%d", i))
		hash, err := copyHashed(stream, path)
		_ = stream.Close()
		if err != nil {
			return nil, fmt.Errorf("restore %s: %w", key, err)
		}
		if hash != files[key] {
			return nil, fmt.Errorf("restore %s: the stored copy is damaged", key)
		}
		staged = append(staged, stagedUpload{key, path})
	}

	return staged, nil
}

// extractUploads copies uploads/<key> out of the archive into work.
func extractUploads(archive *zip.Reader, work string) ([]stagedUpload, error) {
	staged := []stagedUpload{}
	for _, file := range archive.File {
		key, ok := strings.CutPrefix(file.Name, uploadsFolder)
		if !ok || file.FileInfo().IsDir() {
			continue
		}
		if !validUploadKey(key) {
			return nil, fmt.Errorf("unexpected file in backup: %s", file.Name)
		}
		path := filepath.Join(work, fmt.Sprintf("upload-%d", len(staged)))
		if err := extractUpload(file, path); err != nil {
			return nil, fmt.Errorf("restore %s: %w", key, err)
		}
		staged = append(staged, stagedUpload{key, path})
	}

	return staged, nil
}

func extractUpload(file *zip.File, path string) error {
	reader, err := file.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, reader); err != nil {
		_ = out.Close()
		return err
	}

	return out.Close()
}

// Delete removes one archive and the blobs only it needed;
// ErrBackupRunning while a run or restore holds the lock (its cleanup could
// remove the blobs of the run in progress).
func (r *BackupService) Delete(name string) error {
	lock := backupLock()
	if !lock.Get() {
		return ErrBackupRunning
	}
	defer lock.Release()

	disk, err := Disk(backupStorage())
	if err != nil {
		return err
	}
	key := BackupFolder + "/" + name
	if !backupNamePattern.MatchString(name) || disk.Missing(key) {
		return ErrBackupNotFound
	}
	if err := disk.Delete(key); err != nil {
		return err
	}
	r.collect(disk)

	return nil
}
