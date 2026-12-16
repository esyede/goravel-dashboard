package feature

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type BackupTestSuite struct {
	tests.FeatureSuite
	uploads string // uploads disk root
	backups string // backup disk root
}

func TestBackupTestSuite(t *testing.T) {
	suite.Run(t, new(BackupTestSuite))
}

func (s *BackupTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.uploads = s.TempUploadDisk()
	name, root := s.TempDisk()
	services.BackupDisk, s.backups = name, root
	services.BackupInline = true
	s.switchBackup(true)
}

func (s *BackupTestSuite) TearDownTest() {
	services.BackupDisk = ""
	services.BackupInline = false
	services.UploadDisk = ""
}

func (s *BackupTestSuite) switchBackup(on bool) {
	value := "false"
	if on {
		value = "true"
	}
	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(services.FeatureBackup): value}))
}

// The feature starts off: no menu, no page.
func (s *BackupTestSuite) TestOffByDefault() {
	s.switchBackup(false)
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")

	s.NotContains(s.Content(s.Get(admin, "/admin/dashboard")), `href="/admin/backups"`)
	s.Get(admin, "/admin/backups").AssertNotFound()

	spec, ok := services.FeatureSpecOf(services.FeatureBackup)
	s.True(ok)
	s.True(spec.Off)
}

// One archive holds the dump and a manifest naming every upload the
// database refers to; each upload is stored once as a blob of its content
// (the banner and the news image are the same picture: one blob). A file
// the disk lost is listed as missing instead of failing the run.
func (s *BackupTestSuite) TestArchivesTheDatabaseAndTheUploads() {
	user := s.User("Budi", "budi@example.com")
	kyc, err := services.NewKYCService().Submit(user, services.KYCInput{Document: pngBytes(), Selfie: pngBytes()})
	s.Require().Nil(err)
	banner, err := services.NewBannerService().Create(nil, services.BannerInput{Title: "Promo", Active: true, Image: pngBytes()})
	s.Require().Nil(err)
	image, err := services.StoreNewsImage(pngBytes())
	s.Require().Nil(err)
	s.Nil(facades.Orm().Query().Create(&models.News{Title: "Hi", Format: services.NewsFormatHTML, Body: `<p>x</p><img src="` + image + `" alt="">`}))
	gone, err := services.NewBannerService().Create(nil, services.BannerInput{Title: "Gone", Image: pngBytes()})
	s.Require().Nil(err)
	s.Nil(os.Remove(filepath.Join(s.uploads, services.BannerFolder, gone.ImageFile)))

	result, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	s.Equal(4, result.Uploads)
	s.Equal(3, result.Stored)
	s.Equal(1, result.Missing)

	entries := s.readArchive(filepath.Join(s.backups, services.BackupFolder, result.Name))
	s.Contains(entries, "manifest.json")
	for name := range entries {
		s.False(strings.HasPrefix(name, "uploads/"), "uploads live in blobs, not in each archive: %s", name)
	}

	var manifest map[string]any
	s.Nil(json.Unmarshal(entries["manifest.json"], &manifest))
	files := manifest["files"].(map[string]any)
	for _, key := range []string{"kyc/" + kyc.DocumentFile, "kyc/" + kyc.SelfieFile, "banners/" + banner.ImageFile, "news-images/" + filepath.Base(image)} {
		s.Contains(files, key)
	}
	s.Equal(files["banners/"+banner.ImageFile], files["news-images/"+filepath.Base(image)])
	blob, err := os.ReadFile(filepath.Join(s.backups, services.BackupBlobFolder, files["banners/"+banner.ImageFile].(string)))
	s.Nil(err)
	s.Equal(pngBytes(), blob)
	s.FileExists(filepath.Join(s.backups, services.BackupFolder, strings.TrimSuffix(result.Name, ".zip")+".json"))
	s.Equal(facades.Orm().Query().Driver(), manifest["database"])
	s.Equal([]any{"banners/" + gone.ImageFile}, manifest["missing_uploads"])
	s.Equal(float64(1), manifest["tables"].(map[string]any)["users"])
	s.NotContains(entries, "database/migrations.jsonl", "a restore runs the migrations of its own code")
	lines := strings.Split(strings.TrimSpace(string(entries["database/users.jsonl"])), "\n")
	s.Require().Len(lines, 2)
	s.Contains(lines[0], `"columns":[`)
	s.Contains(lines[1], `"budi@example.com"`)
	s.NotContains(string(entries["manifest.json"]), facades.Config().GetString("app.key"))
}

// A run only sends the uploads no kept backup has yet.
func (s *BackupTestSuite) TestUploadsAreIncremental() {
	_, err := services.NewBannerService().Create(nil, services.BannerInput{Title: "One", Image: pngBytes()})
	s.Require().Nil(err)
	first, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	s.Equal(1, first.Stored)

	second, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	s.Equal(1, second.Uploads)
	s.Equal(0, second.Stored)

	kyc, err := services.NewKYCService().Submit(s.User("Budi", "budi@example.com"), services.KYCInput{Document: pngBytes(), Selfie: pngBytes()})
	s.Require().Nil(err)
	s.NotEmpty(kyc.DocumentFile)
	third, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	s.Equal(3, third.Uploads)
	s.Equal(2, third.Stored)
}

// Blobs go when no kept archive needs them any more (prune or delete);
// shared ones stay.
func (s *BackupTestSuite) TestUnneededBlobsAreDeleted() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"backup.keep": "1"}))
	banners := services.NewBannerService()
	kept, err := banners.Create(nil, services.BannerInput{Title: "Kept", Image: pngBytes()})
	s.Require().Nil(err)
	kyc, err := services.NewKYCService().Submit(s.User("Budi", "budi@example.com"), services.KYCInput{Document: pngBytes(), Selfie: pngBytes()})
	s.Require().Nil(err)
	first, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	blobs := s.blobs()
	s.Len(blobs, 3)

	_, err = facades.Orm().Query().Where("id", kyc.ID).Delete(&models.KycSubmission{})
	s.Require().Nil(err)
	second, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	s.Equal(1, second.Pruned)
	s.NoFileExists(filepath.Join(s.backups, services.BackupFolder, strings.TrimSuffix(first.Name, ".zip")+".json"))
	left := s.blobs()
	s.Len(left, 1, "only the banner is still needed")

	s.Nil(services.NewBackupService().Delete(second.Name))
	s.Empty(s.blobs())
	s.NotEmpty(kept.ImageFile)
}

// A downloaded backup carries its uploads and restores even when the
// backup disk lost every blob.
func (s *BackupTestSuite) TestDownloadRestoresOnItsOwn() {
	banner, err := services.NewBannerService().Create(nil, services.BannerInput{Title: "Promo", Image: pngBytes()})
	s.Require().Nil(err)
	result, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	path := filepath.Join(s.T().TempDir(), result.Name)
	file, err := os.Create(path)
	s.Require().Nil(err)
	s.Require().Nil(services.NewBackupService().Export(result.Name, file))
	s.Nil(file.Close())
	s.Equal(pngBytes(), s.readArchive(path)["uploads/banners/"+banner.ImageFile])

	s.Nil(os.RemoveAll(filepath.Join(s.backups, services.BackupBlobFolder)))
	_, err = services.NewBackupService().Restore(filepath.Join(s.backups, services.BackupFolder, result.Name), false)
	s.Require().Error(err, "the archive alone needs its blobs")
	s.Contains(err.Error(), "downloaded zip")

	s.Nil(os.Remove(filepath.Join(s.uploads, services.BannerFolder, banner.ImageFile)))
	restored, err := services.NewBackupService().Restore(path, true)
	s.Require().Nil(err)
	s.Equal(1, restored.Uploads)
	data, err := os.ReadFile(filepath.Join(s.uploads, services.BannerFolder, banner.ImageFile))
	s.Nil(err)
	s.Equal(pngBytes(), data)
}

func (s *BackupTestSuite) blobs() []string {
	entries, err := os.ReadDir(filepath.Join(s.backups, services.BackupBlobFolder))
	if os.IsNotExist(err) {
		return nil
	}
	s.Require().Nil(err)
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return names
}

// After a run only the newest backup.keep archives are left.
func (s *BackupTestSuite) TestKeepsTheNewest() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"backup.keep": "2"}))
	dir := filepath.Join(s.backups, services.BackupFolder)
	s.Require().Nil(os.MkdirAll(dir, 0o755))
	for _, name := range []string{"backup-20200101-000000.zip", "backup-20210101-000000.zip", "backup-20220101-000000.zip", "notes.txt"} {
		s.Nil(os.WriteFile(filepath.Join(dir, name), []byte("old"), 0o600))
	}

	result, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	s.Equal(2, result.Pruned)

	list, err := services.NewBackupService().List()
	s.Nil(err)
	s.Require().Len(list, 2)
	s.Equal(result.Name, list[0].Name)
	s.Equal("backup-20220101-000000.zip", list[1].Name)
	s.FileExists(filepath.Join(dir, "notes.txt"), "only archives are pruned")
}

// Two runs within one second both stay (the second never overwrites).
func (s *BackupTestSuite) TestBackToBackRunsKeepBoth() {
	first, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	second, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	s.NotEqual(first.Name, second.Name)

	list, err := services.NewBackupService().List()
	s.Nil(err)
	s.Len(list, 2)
}

// The admin runs, downloads and deletes backups; each step is logged and a
// name outside the pattern is never resolved.
func (s *BackupTestSuite) TestAdminManagesBackups() {
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")

	page := s.Content(s.Get(admin, "/admin/backups"))
	s.Contains(page, "data-backup-key")
	s.Contains(page, "No backups yet.")
	s.Contains(s.Content(s.Get(admin, "/admin/dashboard")), `href="/admin/backups"`)

	s.PostForm(admin, "/admin/backups", "").AssertFound()
	list, err := services.NewBackupService().List()
	s.Require().Nil(err)
	s.Require().Len(list, 1)
	name := list[0].Name
	s.Contains(s.Content(s.Get(admin, "/admin/backups")), `data-backup="`+name+`"`)

	download := s.Get(admin, "/admin/backups/"+name+"/download")
	download.AssertOk()
	download.AssertHeader("Content-Type", "application/zip")
	body := []byte(s.Content(download))
	archive, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	s.Require().Nil(err)
	_, err = archive.Open("manifest.json")
	s.Nil(err)
	s.Get(admin, "/admin/backups/..%2F..%2Fsecret/download").AssertNotFound()

	res, err := s.Http(s.T()).WithCookie(admin).WithHeader("Content-Type", "application/x-www-form-urlencoded").Delete("/admin/backups/"+name, strings.NewReader(""))
	s.Require().Nil(err)
	res.AssertFound()
	s.NoFileExists(filepath.Join(s.backups, services.BackupFolder, name))

	for _, action := range []string{"admin.backup_started", "admin.backup_downloaded", "admin.backup_deleted"} {
		count, err := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", action).Count()
		s.Nil(err)
		s.Equal(int64(1), count, action)
	}
}

// A failed run (here: the uploads disk is misconfigured) is an error,
// writes nothing, and the panel shows it.
func (s *BackupTestSuite) TestFailureIsShown() {
	_, err := services.NewBannerService().Create(nil, services.BannerInput{Title: "Promo", Image: pngBytes()})
	s.Require().Nil(err)
	services.UploadDisk = "missing_disk"
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")

	_, err = services.NewBackupService().Run()
	s.Require().Error(err)
	s.Contains(err.Error(), "missing_disk")
	list, err := services.NewBackupService().List()
	s.Nil(err)
	s.Empty(list)

	page := s.Content(s.Get(admin, "/admin/backups"))
	s.Contains(page, "data-backup-failed")
	s.Contains(page, "missing_disk")
}

// A restore replaces every row and the uploads with the archive's: rows
// written after the backup go, changed ones come back with their ids and
// times, lost files return, and new rows still get fresh ids.
func (s *BackupTestSuite) TestRestorePutsTheBackupBack() {
	user := s.User("Budi", "budi@example.com")
	banner, err := services.NewBannerService().Create(nil, services.BannerInput{Title: "Promo", Active: true, Image: pngBytes()})
	s.Require().Nil(err)
	var before models.User
	s.Require().Nil(facades.Orm().Query().Find(&before, user.ID)) // times as stored, not as built
	result, err := services.NewBackupService().Run()
	s.Require().Nil(err)

	_, err = facades.Orm().Query().Model(&models.User{}).Where("id", user.ID).Update("name", "Changed")
	s.Require().Nil(err)
	later := s.User("Later", "later@example.com")
	added, err := services.NewBannerService().Create(nil, services.BannerInput{Title: "Added later", Active: true, Image: pngBytes()})
	s.Require().Nil(err)
	s.Nil(os.MkdirAll(filepath.Join(s.uploads, services.KYCFolder), 0o755))
	s.Nil(os.WriteFile(filepath.Join(s.uploads, services.KYCFolder, "0123abcd.bin"), []byte("sealed"), 0o600))
	s.Nil(services.NewBannerService().Delete(banner))
	s.NoFileExists(filepath.Join(s.uploads, services.BannerFolder, banner.ImageFile))

	s.Nil(facades.Artisan().Call("app:restore --force " + result.Name))

	var users []models.User
	s.Nil(facades.Orm().Query().Order("id").Find(&users))
	s.Require().Len(users, 1)
	s.Equal(user.ID, users[0].ID)
	s.Equal("Budi", users[0].Name)
	s.Equal(before.CreatedAt.StdTime(), users[0].CreatedAt.StdTime())
	var restored models.Banner
	s.Nil(facades.Orm().Query().Find(&restored, banner.ID))
	s.Equal(banner.ImageFile, restored.ImageFile)
	s.True(restored.IsActive)
	data, err := os.ReadFile(filepath.Join(s.uploads, services.BannerFolder, banner.ImageFile))
	s.Nil(err)
	s.Equal(pngBytes(), data)

	// Uploads added after the backup went with their rows.
	s.NoFileExists(filepath.Join(s.uploads, services.BannerFolder, added.ImageFile))
	s.NoFileExists(filepath.Join(s.uploads, services.KYCFolder, "0123abcd.bin"))

	// An id handed out after the backup is not handed out again: a session
	// still holding it must not sign in to the new account.
	fresh := s.User("Fresh", "fresh@example.com")
	s.Greater(fresh.ID, later.ID)
}

// A zip that is not a backup is refused before anything is touched.
func (s *BackupTestSuite) TestRestoreRefusesOtherZips() {
	s.User("Budi", "budi@example.com")
	path := filepath.Join(s.T().TempDir(), "other.zip")
	file, err := os.Create(path)
	s.Require().Nil(err)
	archive := zip.NewWriter(file)
	entry, err := archive.Create("database/users.jsonl")
	s.Require().Nil(err)
	_, _ = entry.Write([]byte(`{"columns":["id"]}` + "\n"))
	s.Nil(archive.Close())
	s.Nil(file.Close())

	_, err = services.NewBackupService().Restore(path, true)
	s.Require().Error(err)
	s.Contains(err.Error(), "manifest.json")
	count, err := facades.Orm().Query().Model(&models.User{}).Count()
	s.Nil(err)
	s.Equal(int64(1), count)
}

// A second run while one holds the lock is refused.
// The lock lives in the database, so it holds across instances whatever
// their cache store: while another instance runs (or restores), no run
// starts and no archive is deleted (its cleanup could remove the blobs the
// other run is still writing).
func (s *BackupTestSuite) TestOneRunAtATime() {
	first, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	s.False(services.NewBackupService().Running())

	elsewhere := services.NewDBLock("backup:running", time.Hour)
	s.Require().True(elsewhere.Get())
	s.False(services.NewDBLock("backup:running", time.Hour).Get())

	_, err = services.NewBackupService().Run()
	s.True(errors.Is(err, services.ErrBackupRunning))
	s.True(errors.Is(services.NewBackupService().Start(), services.ErrBackupRunning))
	s.True(errors.Is(services.NewBackupService().Delete(first.Name), services.ErrBackupRunning))
	s.True(services.NewBackupService().Running())

	elsewhere.Release()
	s.False(services.NewBackupService().Running())
	s.Nil(services.NewBackupService().Delete(first.Name))
}

// A lock whose holder died (expired) is taken over.
func (s *BackupTestSuite) TestExpiredLockIsTakenOver() {
	dead := services.NewDBLock("backup:running", -time.Minute)
	s.Require().True(dead.Get())
	s.False(services.NewBackupService().Running())

	_, err := services.NewBackupService().Run()
	s.Nil(err)
}

// readArchive reads the entries of a zip, opening a sealed archive first.
func (s *BackupTestSuite) readArchive(path string) map[string][]byte {
	path, err := services.NewBackupService().Unseal(path, s.T().TempDir(), true)
	s.Require().Nil(err)
	archive, err := zip.OpenReader(path)
	s.Require().Nil(err)
	defer archive.Close()
	entries := map[string][]byte{}
	for _, file := range archive.File {
		reader, err := file.Open()
		s.Require().Nil(err)
		data, err := io.ReadAll(bufio.NewReader(reader))
		s.Require().Nil(err)
		_ = reader.Close()
		entries[file.Name] = data
	}

	return entries
}

// A running server announces itself; app:restore refuses beside it unless
// told otherwise, and works again once the server stopped.
func (s *BackupTestSuite) TestRestoreRefusesWhileServersRun() {
	stop := make(chan struct{})
	done := services.StartInstanceBeat(stop)
	s.Eventually(func() bool {
		running, err := services.RunningInstances()
		return err == nil && len(running) == 1
	}, 2*time.Second, 20*time.Millisecond)

	err := facades.Artisan().Call("app:restore --force missing.zip")
	s.Require().NotNil(err)
	s.Contains(err.Error(), "stop the app first")

	// Past the guard, the missing backup is the next complaint.
	err = facades.Artisan().Call("app:restore --force --while-running missing.zip")
	s.Require().NotNil(err)
	s.NotContains(err.Error(), "stop the app first")

	close(stop)
	<-done
	running, err := services.RunningInstances()
	s.Nil(err)
	s.Empty(running)
}

// The stored archive is sealed: it starts with the magic and none of the
// rows read through.
func (s *BackupTestSuite) TestStoredArchiveIsEncrypted() {
	s.User("Budi", "budi.sealed@example.com")
	result, err := services.NewBackupService().Run()
	s.Require().Nil(err)

	stored, err := os.ReadFile(filepath.Join(s.backups, services.BackupFolder, result.Name))
	s.Require().Nil(err)
	s.Equal([]byte{0x42, 0x4B, 0x45, 0x4E, 0x43, 0x00, 0x00, 0x01}, stored[:8])
	s.Equal(int64(len(stored)), result.Size)
	s.NotContains(string(stored), "budi.sealed@example.com")
	s.NotContains(string(stored), "manifest.json")
	_, err = zip.NewReader(bytes.NewReader(stored), int64(len(stored)))
	s.Error(err, "not a zip as stored")

	entries := s.readArchive(filepath.Join(s.backups, services.BackupFolder, result.Name))
	s.Contains(string(entries["database/users.jsonl"]), "budi.sealed@example.com")
	s.Contains(string(entries["manifest.json"]), `"format": 4`)
}

// One byte changed anywhere, or the archive cut short, and the restore
// stops before any row is touched.
func (s *BackupTestSuite) TestTamperedArchiveIsRefused() {
	s.User("Budi", "budi@example.com")
	result, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	s.User("Later", "later@example.com")
	path := filepath.Join(s.backups, services.BackupFolder, result.Name)
	stored, err := os.ReadFile(path)
	s.Require().Nil(err)

	flipped := bytes.Clone(stored)
	flipped[len(flipped)/2] ^= 0x01
	header := bytes.Clone(stored)
	header[10] ^= 0x01
	for name, data := range map[string][]byte{
		"flipped":   flipped,
		"header":    header,
		"truncated": stored[:len(stored)-1],
		"no chunks": stored[:15],
	} {
		s.Require().Nil(os.WriteFile(path, data, 0o600))
		err := facades.Artisan().Call("app:restore --force " + result.Name)
		s.Require().Error(err, name)
		s.ErrorIs(err, services.ErrBackupSeal, name)
		count, err := facades.Orm().Query().Model(&models.User{}).Count()
		s.Nil(err)
		s.Equal(int64(2), count, name)
	}
}

// A plain zip (an older backup, or a download) is refused unless the
// operator allows it.
func (s *BackupTestSuite) TestPlainZipNeedsAllowUnencrypted() {
	s.User("Budi", "budi@example.com")
	result, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	plain := filepath.Join(s.T().TempDir(), result.Name)
	file, err := os.Create(plain)
	s.Require().Nil(err)
	s.Require().Nil(services.NewBackupService().Export(result.Name, file))
	s.Nil(file.Close())
	s.User("Later", "later@example.com")

	err = facades.Artisan().Call("app:restore --force " + plain)
	s.Require().Error(err)
	s.ErrorIs(err, services.ErrBackupUnencrypted)
	count, err := facades.Orm().Query().Model(&models.User{}).Count()
	s.Nil(err)
	s.Equal(int64(2), count)

	s.Nil(facades.Artisan().Call("app:restore --force --allow-unencrypted " + plain))
	count, err = facades.Orm().Query().Model(&models.User{}).Count()
	s.Nil(err)
	s.Equal(int64(1), count)

	// A legacy plain archive on the disk still downloads.
	data, err := os.ReadFile(plain)
	s.Require().Nil(err)
	s.Require().Nil(os.WriteFile(filepath.Join(s.backups, services.BackupFolder, "backup-20200101-000000.zip"), data, 0o600))
	var download bytes.Buffer
	s.Require().Nil(services.NewBackupService().Export("backup-20200101-000000.zip", &download))
	_, err = zip.NewReader(bytes.NewReader(download.Bytes()), int64(download.Len()))
	s.Nil(err)
}

// After APP_KEY is rotated, an archive sealed under the old key still
// opens while OLD_APP_KEY holds it.
func (s *BackupTestSuite) TestArchiveOpensWithThePreviousKey() {
	s.User("Budi", "budi@example.com")
	result, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	s.User("Later", "later@example.com")

	old := facades.Config().GetString("app.key")
	facades.Config().Add("app.key", "NEWKEY0123456789abcdefghijklmnop")
	defer facades.Config().Add("app.key", old)

	err = facades.Artisan().Call("app:restore --force " + result.Name)
	s.Require().Error(err)
	s.ErrorIs(err, services.ErrBackupSeal)

	s.T().Setenv("OLD_APP_KEY", old)
	s.Nil(facades.Artisan().Call("app:restore --force " + result.Name))
	count, err := facades.Orm().Query().Model(&models.User{}).Count()
	s.Nil(err)
	s.Equal(int64(1), count)
}

// bannerBlob is the blob path the index of archive lists for the banner.
func (s *BackupTestSuite) bannerBlob(archive, imageFile string) string {
	raw, err := os.ReadFile(filepath.Join(s.backups, services.BackupFolder, strings.TrimSuffix(archive, ".zip")+".json"))
	s.Require().Nil(err)
	var index struct{ Files map[string]string }
	s.Require().Nil(json.Unmarshal(raw, &index))
	hash := index.Files[services.BannerFolder+"/"+imageFile]
	s.Require().NotEmpty(hash)

	return filepath.Join(s.backups, services.BackupBlobFolder, hash)
}

// A run stopped after writing its index leaves no archive and no blob;
// the next run must still store the upload.
func (s *BackupTestSuite) TestRunCutShortDoesNotLeaveUploadsUnstored() {
	banner, err := services.NewBannerService().Create(nil, services.BannerInput{Title: "Promo", Image: pngBytes()})
	s.Require().Nil(err)
	first, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	blob := s.bannerBlob(first.Name, banner.ImageFile)
	s.Nil(os.Remove(filepath.Join(s.backups, services.BackupFolder, first.Name)))
	s.Nil(os.Remove(blob))

	second, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	s.Equal(1, second.Stored)
	s.FileExists(blob)
}

// A damaged blob stops the restore before the database is replaced.
func (s *BackupTestSuite) TestDamagedBlobStopsTheRestoreBeforeTheDatabase() {
	banner, err := services.NewBannerService().Create(nil, services.BannerInput{Title: "Promo", Image: pngBytes()})
	s.Require().Nil(err)
	user := s.User("Budi", "budi@example.com")
	result, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	s.Nil(os.WriteFile(s.bannerBlob(result.Name, banner.ImageFile), []byte("something else"), 0o600))
	_, err = facades.Orm().Query().Where("id", user.ID).Delete(&models.User{})
	s.Require().Nil(err)

	path, err := services.NewBackupService().Fetch(result.Name, s.T().TempDir())
	s.Require().Nil(err)
	_, err = services.NewBackupService().Restore(path, false)
	s.Error(err)
	count, err := facades.Orm().Query().Model(&models.User{}).Where("id", user.ID).Count()
	s.Nil(err)
	s.Zero(count, "nothing was restored")
}

func (s *BackupTestSuite) TestScopedOperatorsCannotUseOtherAdminRoutes() {
	reviewer := models.Admin{Name: "Reviewer", Email: "reviewer@example.com", AccessRole: "kyc"}
	operator := models.Admin{Name: "Backup", Email: "backups@example.com", AccessRole: "backup"}
	s.Require().NoError(facades.Orm().Query().Create(&reviewer))
	s.Require().NoError(facades.Orm().Query().Create(&operator))

	reviewerCookie := s.AdminLogin(reviewer.Email)
	s.Get(reviewerCookie, "/admin/backups").AssertForbidden()
	s.Get(reviewerCookie, "/admin/settings").AssertForbidden()
	operatorCookie := s.AdminLogin(operator.Email)
	s.Equal("/admin/backups", s.Get(operatorCookie, "/admin/dashboard").Headers().Get("Location"))
	s.Get(operatorCookie, "/admin/backups").AssertOk()
}

func (s *BackupTestSuite) TestHealthDetectsFailureStalenessAndMissingArchive() {
	backups := services.NewBackupService()
	issue, err := backups.HealthIssue()
	s.Require().NoError(err)
	s.Equal("no complete backup has been recorded", issue)

	result, err := backups.Run()
	s.Require().NoError(err)
	issue, err = backups.HealthIssue()
	s.Require().NoError(err)
	s.Empty(issue)

	previous := services.BackupDisk
	services.BackupDisk = "missing-backup-disk"
	_, err = backups.Run()
	services.BackupDisk = previous
	s.Require().Error(err)
	issue, err = backups.HealthIssue()
	s.Require().NoError(err)
	s.Equal("the latest backup failed", issue)

	result, err = backups.Run()
	s.Require().NoError(err)
	_, err = facades.DB().Table("backup_health").Where("id", 1).Update(map[string]any{"success_at": time.Now().Add(-32 * time.Hour).Unix()})
	s.Require().NoError(err)
	issue, err = backups.HealthIssue()
	s.Require().NoError(err)
	s.Equal("the latest complete backup is too old", issue)

	_, err = facades.DB().Table("backup_health").Where("id", 1).Update(map[string]any{"success_at": time.Now().Unix()})
	s.Require().NoError(err)
	s.Require().NoError(os.Remove(filepath.Join(s.backups, services.BackupFolder, result.Name)))
	issue, err = backups.HealthIssue()
	s.Require().NoError(err)
	s.Equal("the latest complete archive is absent from the backup disk", issue)
}

func (s *BackupTestSuite) TestRestoreInvalidatesOldCredentialsAndSessions() {
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")
	user := s.User("Member", "member@saas.test")
	link, err := services.NewAuthService().RequestMagicLink(user.Email)
	s.Require().NoError(err)
	s.Get(admin, "/admin/dashboard").AssertOk()

	result, err := services.NewBackupService().Run()
	s.Require().NoError(err)
	_, err = services.NewBackupService().Restore(filepath.Join(s.backups, services.BackupFolder, result.Name), false)
	s.Require().NoError(err)

	_, _, err = services.NewAuthService().ConsumeMagicLink(link, "en")
	s.ErrorIs(err, services.ErrInvalidLink)
	s.Get(admin, "/admin/dashboard").AssertFound()
	fresh := s.AdminLogin("admin@saas.test")
	s.Get(fresh, "/admin/dashboard").AssertOk()
}
