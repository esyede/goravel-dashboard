package feature

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AdminLogsTestSuite struct {
	tests.FeatureSuite
	auth *services.AdminAuthService
}

func TestAdminLogsTestSuite(t *testing.T) {
	suite.Run(t, new(AdminLogsTestSuite))
}

func (s *AdminLogsTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAdminAuthService()
	s.Nil(os.MkdirAll(services.LogDir, 0o755))
}

func (s *AdminLogsTestSuite) TearDownTest() {
	for _, name := range []string{"m8-fe.log", "m8-a.log", "m8-b.log"} {
		_ = os.Remove(filepath.Join(services.LogDir, name))
	}
}

func (s *AdminLogsTestSuite) write(name, content string) {
	s.Nil(os.WriteFile(filepath.Join(services.LogDir, name), []byte(content), 0o644))
}

func (s *AdminLogsTestSuite) TestListShowSearchDelete() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	s.write("m8-fe.log", "alpha\nneedle here\n")

	body := s.Content(s.Get(cookie, "/admin/logs"))
	s.Contains(body, "m8-fe.log")

	show := s.Content(s.Get(cookie, "/admin/logs/m8-fe.log"))
	s.Contains(show, "alpha")
	s.Contains(show, "needle here")

	// Lines without a log header belong to the entry before them.
	found := s.Content(s.Get(cookie, "/admin/logs/m8-fe.log?q=needle"))
	s.Contains(found, `data-total="1"`)
	s.Contains(found, "needle here")

	res, err := s.Http(s.T()).WithCookie(cookie).Delete("/admin/logs/m8-fe.log", nil)
	s.Nil(err)
	res.AssertFound()
	_, statErr := os.Stat(filepath.Join(services.LogDir, "m8-fe.log"))
	s.True(os.IsNotExist(statErr))

	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "admin.log_file_deleted").FirstOrFail(&row))
	s.Equal("admin", row.ActorType)
	s.Contains(string(row.Properties), "m8-fe.log")
}

func (s *AdminLogsTestSuite) TestDownloadStreamsFile() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	s.write("m8-fe.log", "download me\n")

	res, err := s.Http(s.T()).WithCookie(cookie).Get("/admin/logs/m8-fe.log/download")
	s.Nil(err)
	res.AssertOk()
	s.Contains(res.Headers().Get("Content-Disposition"), "m8-fe.log")
	body, err := res.Content()
	s.Nil(err)
	s.Contains(body, "download me")

	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "admin.log_downloaded").FirstOrFail(&row))
	s.Equal("admin", row.ActorType)
	s.JSONEq(`{"file":"m8-fe.log"}`, string(row.Properties))
}

// TestPathTraversalRejected is the M8-3 acceptance: ../, absolute paths and
// .env-style names all answer 404 on every log endpoint.
func (s *AdminLogsTestSuite) TestPathTraversalRejected() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	for _, target := range []string{
		url.PathEscape("../goravel.log"),
		url.PathEscape("..") + "%2F..%2F.env",
		"%2Fetc%2Fpasswd",
		".env",
		"..%2Fapp%2Fservices%2Fuser_service.go",
	} {
		for _, path := range []string{
			"/admin/logs/" + target,
			"/admin/logs/" + target + "/download",
		} {
			res := s.Get(cookie, path)
			res.AssertNotFound()
		}

		res, err := s.Http(s.T()).WithCookie(cookie).Delete("/admin/logs/"+target, nil)
		s.Nil(err)
		res.AssertNotFound()
	}

	// Legitimate files keep working afterwards.
	s.write("m8-fe.log", "ok\n")
	s.Get(cookie, "/admin/logs/m8-fe.log").AssertOk()
}

// "Search all files" returns matches with their file and line number.
func (s *AdminLogsTestSuite) TestSearchAllFiles() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	s.write("m8-a.log", "first\nzebra-marker in a\n")
	s.write("m8-b.log", "zebra-marker in b\n")

	body := s.Content(s.Get(cookie, "/admin/logs?q=zebra-marker"))
	s.Contains(body, "m8-a.log:2</a>")
	s.Contains(body, "zebra-marker in a")
	s.Contains(body, "m8-b.log:1</a>")
	s.Contains(body, "zebra-marker in b")

	// The file viewer also receives the sidebar list.
	show := s.Content(s.Get(cookie, "/admin/logs/m8-a.log"))
	s.Contains(show, `data-file="m8-b.log"`)
}

// "Search all files" results are paginated like the activity log.
func (s *AdminLogsTestSuite) TestSearchAllPaginated() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	content := strings.Builder{}
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&content, "marker line %d\n", i)
	}
	s.write("m8-a.log", content.String())

	page2 := s.Content(s.Get(cookie, "/admin/logs?q=marker&per_page=25&page=2"))
	s.Contains(page2, `data-total="30"`)
	s.Contains(page2, `aria-current="page">2<`)
	s.Contains(page2, "marker line 26<")
	s.NotContains(page2, "marker line 25<")

	page1 := s.Content(s.Get(cookie, "/admin/logs?q=marker&per_page=25"))
	s.Contains(page1, "marker line 25<")
	s.NotContains(page1, "marker line 26<")
}

// "Delete multiple" removes every listed file and skips names outside the whitelist.
func (s *AdminLogsTestSuite) TestDeleteMultiple() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	s.write("m8-a.log", "a\n")
	s.write("m8-b.log", "b\n")

	form := url.Values{"files[]": {"m8-a.log", "m8-b.log", "../.env"}}.Encode()
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Delete("/admin/logs", strings.NewReader(form))
	s.Nil(err)
	res.AssertFound()

	for _, name := range []string{"m8-a.log", "m8-b.log"} {
		_, statErr := os.Stat(filepath.Join(services.LogDir, name))
		s.True(os.IsNotExist(statErr), name)
	}
	count, err := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", "admin.log_file_deleted").Count()
	s.Nil(err)
	s.Equal(int64(2), count)
}

// Inertia writes must redirect with 303 so the browser follows up with a GET
// (with 302 the XHR repeats DELETE against the redirect target).
func (s *AdminLogsTestSuite) TestHtmxDeleteNavigatesWithHXLocation() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	// htmx gets an in-app navigation instead of a redirect the XHR would follow.
	s.write("m8-a.log", "a\n")
	res, err := s.Http(s.T()).WithCookie(cookie).WithHeader("HX-Request", "true").Delete("/admin/logs/m8-a.log", nil)
	s.Nil(err)
	res.AssertOk()
	s.Equal("/admin/logs", res.Headers().Get("HX-Location"))
	s.Empty(res.Headers().Get("Location"))

	// Plain requests keep the classic 302.
	s.write("m8-b.log", "b\n")
	res, err = s.Http(s.T()).WithCookie(cookie).Delete("/admin/logs/m8-b.log", nil)
	s.Nil(err)
	res.AssertFound()
}

// The viewer pages through the whole file, newest entry first, with level
// filters, a literal search and stack traces kept with their entry.
func (s *AdminLogsTestSuite) TestEntriesArePaginated() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	var b strings.Builder
	for i := 1; i <= 30; i++ {
		level := "info"
		if i%10 == 0 {
			level = "error"
		}
		fmt.Fprintf(&b, "[2026-11-21 10:00:%02d.000] local.%s: entry %d\n", i, level, i)
		if level == "error" {
			fmt.Fprintf(&b, "[Trace] frame for %d\n", i)
		}
	}
	s.write("m8-a.log", b.String())

	first := s.Content(s.Get(cookie, "/admin/logs/m8-a.log"))
	s.Contains(first, `data-total="30"`)
	s.Contains(first, `?page=2"`)
	s.Contains(first, `data-level="error" data-count="3"`)
	s.Contains(first, `data-level="info" data-count="27"`)
	s.Contains(first, `data-entry="30"`)
	s.NotContains(first, `data-entry="20"`, "10 per page by default")
	s.Contains(first, "[Trace] frame for 30")

	second := s.Content(s.Get(cookie, "/admin/logs/m8-a.log?per_page=25&page=2"))
	s.Contains(second, `aria-current="page">2<`)
	s.Contains(second, `data-entry="5"`)
	s.Contains(second, `data-entry="1"`)

	errorsOnly := s.Content(s.Get(cookie, "/admin/logs/m8-a.log?levels=error"))
	s.Contains(errorsOnly, `data-total="3"`)
	s.NotContains(errorsOnly, `data-entry-level="info"`)

	found := s.Content(s.Get(cookie, "/admin/logs/m8-a.log?q=entry+2&per_page=25"))
	s.Contains(found, ">entry 2</small>")
	s.NotContains(found, ">entry 3</small>")
}

func (s *AdminLogsTestSuite) TestGuestsRedirectedToAdminLogin() {
	res, err := s.Http(s.T()).Get("/admin/logs")
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/login", res.Headers().Get("Location"))
}

// Entries and the cross-file search filter on the entry's day; continuation
// lines (stack traces) belong to the entry above them.
func (s *AdminLogsTestSuite) TestEntriesFilterByDateRange() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	s.write("m8-a.log", "[2026-11-20 09:00:00.000] local.info: marker early\n"+
		"[2026-11-21 09:00:00.000] local.error: marker middle\n[Trace] marker frame\n"+
		"[2026-11-22 09:00:00.000] local.info: marker late\n")

	middle := s.Content(s.Get(cookie, "/admin/logs/m8-a.log?from=2026-11-21&to=2026-11-21"))
	s.Contains(middle, `data-total="1"`)
	s.Contains(middle, ">marker middle</small>")
	s.Contains(middle, `data-level="error" data-count="1"`)
	s.Contains(middle, `data-level="info" data-count="0"`)

	open := s.Content(s.Get(cookie, "/admin/logs/m8-a.log?from=2026-11-21"))
	s.Contains(open, `data-total="2"`)

	search := s.Content(s.Get(cookie, "/admin/logs?q=marker&from=2026-11-21&to=2026-11-21"))
	s.Contains(search, `data-total="2"`) // the entry line and its trace line
	s.Contains(search, "marker frame")
	s.NotContains(search, "marker early")
}

// Hours narrow entries within the day (a range may wrap midnight), and the
// file list shows the dates each file covers.
func (s *AdminLogsTestSuite) TestEntriesFilterByHourAndFilesShowSpan() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	s.write("m8-a.log", "[2026-11-20 01:00:00.000] local.info: night one\n"+
		"[2026-11-20 09:30:00.000] local.info: morning\n"+
		"[2026-11-21 23:15:00.000] local.info: night two\n")

	morning := s.Content(s.Get(cookie, "/admin/logs/m8-a.log?hour_from=08&hour_to=12"))
	s.Contains(morning, `data-total="1"`)
	s.Contains(morning, ">morning</small>")

	night := s.Content(s.Get(cookie, "/admin/logs/m8-a.log?hour_from=22&hour_to=02"))
	s.Contains(night, `data-total="2"`)
	s.NotContains(night, ">morning</small>")

	// Malformed hours are ignored.
	s.Contains(s.Content(s.Get(cookie, "/admin/logs/m8-a.log?hour_from=7&hour_to=99")), `data-total="3"`)

	// The file list: only the name links, and one date per file (the span
	// of a file whose entries cover several days).
	list := s.Content(s.Get(cookie, "/admin/logs"))
	s.Contains(list, `data-span="2026-11-20/2026-11-21"`)
	s.Contains(list, `<a href="/admin/logs/m8-a.log" class="log-file-name text-mono" data-full="m8-a.log">m8-a.log</a>`)
	s.Contains(list, `data-span="2026-11-20/2026-11-21">142 B · 2026-11-20 – 2026-11-21</small></div>`)
}
