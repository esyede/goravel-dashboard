package feature

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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
}

func (s *BackupTestSuite) switchBackup(on bool) {
	value := "false"
	if on {
		value = "true"
	}
	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(services.FeatureBackup): value}))
}

// needsDumpTool skips when the database client tool is not installed.
func (s *BackupTestSuite) needsDumpTool() {
	tool := map[string]string{"postgres": "pg_dump", "mysql": "mysqldump"}[facades.Config().GetString("database.default")]
	if tool == "" {
		return
	}
	if _, err := exec.LookPath(tool); err != nil {
		s.T().Skipf("%s is not installed", tool)
	}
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

// One archive holds the dump, every upload the database refers to (read
// from the uploads disk) and a manifest; a file the disk lost is listed as
// missing instead of failing the run.
func (s *BackupTestSuite) TestArchivesTheDatabaseAndTheUploads() {
	s.needsDumpTool()
	user := s.User("Budi", "budi@example.com")
	kyc, err := services.NewKYCService().Submit(user, services.KYCInput{Document: pngBytes(), Selfie: pngBytes()})
	s.Require().Nil(err)
	banner, err := services.NewBannerService().Create(services.BannerInput{Title: "Promo", Active: true, Image: pngBytes()})
	s.Require().Nil(err)
	image, err := services.StoreNewsImage(pngBytes())
	s.Require().Nil(err)
	s.Nil(facades.Orm().Query().Create(&models.News{Title: "Hi", Format: services.NewsFormatHTML, Body: `<p>x</p><img src="` + image + `" alt="">`}))
	gone, err := services.NewBannerService().Create(services.BannerInput{Title: "Gone", Image: pngBytes()})
	s.Require().Nil(err)
	s.Nil(os.Remove(filepath.Join(s.uploads, services.BannerFolder, gone.ImageFile)))

	result, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	s.Equal(4, result.Uploads)
	s.Equal(1, result.Missing)

	entries := s.readArchive(filepath.Join(s.backups, services.BackupFolder, result.Name))
	for _, name := range []string{
		"manifest.json", "uploads/kyc/" + kyc.DocumentFile, "uploads/kyc/" + kyc.SelfieFile,
		"uploads/banners/" + banner.ImageFile, "uploads/news-images/" + filepath.Base(image),
	} {
		s.Contains(entries, name)
	}
	s.Equal(pngBytes(), entries["uploads/banners/"+banner.ImageFile])

	var manifest map[string]any
	s.Nil(json.Unmarshal(entries["manifest.json"], &manifest))
	s.Equal(facades.Config().GetString("database.default"), manifest["database"])
	s.Equal([]any{"banners/" + gone.ImageFile}, manifest["missing_uploads"])
	dump := entries[manifest["database_file"].(string)]
	s.NotEmpty(dump)
	if manifest["database_file"] == "database.sql" {
		s.Contains(string(dump), "banners")
	}
	s.NotContains(string(entries["manifest.json"]), facades.Config().GetString("app.key"))
}

// After a run only the newest backup.keep archives are left.
func (s *BackupTestSuite) TestKeepsTheNewest() {
	s.needsDumpTool()
	s.Empty(services.NewSettingsService().Update(map[string]string{"backup.keep": "2"}))
	dir := filepath.Join(s.backups, services.BackupFolder)
	s.Require().Nil(os.MkdirAll(dir, 0o755))
	for _, name := range []string{"backup-20200101-000000.tar.gz", "backup-20210101-000000.tar.gz", "backup-20220101-000000.tar.gz", "notes.txt"} {
		s.Nil(os.WriteFile(filepath.Join(dir, name), []byte("old"), 0o600))
	}

	result, err := services.NewBackupService().Run()
	s.Require().Nil(err)
	s.Equal(2, result.Pruned)

	list, err := services.NewBackupService().List()
	s.Nil(err)
	s.Require().Len(list, 2)
	s.Equal(result.Name, list[0].Name)
	s.Equal("backup-20220101-000000.tar.gz", list[1].Name)
	s.FileExists(filepath.Join(dir, "notes.txt"), "only archives are pruned")
}

// Two runs within one second both stay (the second never overwrites).
func (s *BackupTestSuite) TestBackToBackRunsKeepBoth() {
	s.needsDumpTool()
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
	s.needsDumpTool()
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
	download.AssertHeader("Content-Type", "application/gzip")
	saved, err := os.ReadFile(filepath.Join(s.backups, services.BackupFolder, name))
	s.Nil(err)
	s.Equal(string(saved), s.Content(download))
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

// A failed run (here: the dump tool is not on PATH) is an error, writes
// nothing, and the panel shows it.
func (s *BackupTestSuite) TestFailureIsShown() {
	if facades.Config().GetString("database.default") == "sqlite" {
		s.T().Skip("sqlite needs no dump tool")
	}
	s.T().Setenv("PATH", s.T().TempDir())
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")

	_, err := services.NewBackupService().Run()
	s.Require().Error(err)
	s.Contains(err.Error(), "not found")
	list, err := services.NewBackupService().List()
	s.Nil(err)
	s.Empty(list)

	page := s.Content(s.Get(admin, "/admin/backups"))
	s.Contains(page, "data-backup-failed")
	s.Contains(page, "not found")
}

// A second run while one holds the lock is refused.
func (s *BackupTestSuite) TestOneRunAtATime() {
	lock := facades.Cache().Lock("backup:running")
	s.Require().True(lock.Get())
	defer lock.Release()

	_, err := services.NewBackupService().Run()
	s.True(errors.Is(err, services.ErrBackupRunning))
	s.True(errors.Is(services.NewBackupService().Start(), services.ErrBackupRunning))
	s.True(services.NewBackupService().Running())
}

func (s *BackupTestSuite) readArchive(path string) map[string][]byte {
	file, err := os.Open(path)
	s.Require().Nil(err)
	defer file.Close()
	zipped, err := gzip.NewReader(file)
	s.Require().Nil(err)
	archive := tar.NewReader(zipped)
	entries := map[string][]byte{}
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		s.Require().Nil(err)
		data, err := io.ReadAll(archive)
		s.Require().Nil(err)
		entries[header.Name] = data
	}

	return entries
}
