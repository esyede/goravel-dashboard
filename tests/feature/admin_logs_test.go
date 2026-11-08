package feature

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AdminLogsTestSuite struct {
	suite.Suite
	tests.TestCase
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
	_ = os.Remove(filepath.Join(services.LogDir, "m8-fe.log"))
}

func (s *AdminLogsTestSuite) write(name, content string) {
	s.Nil(os.WriteFile(filepath.Join(services.LogDir, name), []byte(content), 0o644))
}

func (s *AdminLogsTestSuite) TestListShowSearchDelete() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	s.write("m8-fe.log", "alpha\nneedle here\n")

	body := s.content(s.get(cookie, "/admin/logs"))
	s.Contains(body, "m8-fe.log")

	show := s.content(s.get(cookie, "/admin/logs/m8-fe.log"))
	s.Contains(show, "alpha")
	s.Contains(show, "needle here")

	found := s.content(s.get(cookie, "/admin/logs/m8-fe.log?q=needle"))
	s.Contains(found, `"matches":["2: needle here"]`)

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
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	s.write("m8-fe.log", "download me\n")

	res, err := s.Http(s.T()).WithCookie(cookie).Get("/admin/logs/m8-fe.log/download")
	s.Nil(err)
	res.AssertOk()
	s.Contains(res.Headers().Get("Content-Disposition"), "m8-fe.log")
	body, err := res.Content()
	s.Nil(err)
	s.Contains(body, "download me")
}

// TestPathTraversalRejected is the M8-3 acceptance: ../, absolute paths and
// .env-style names all answer 404 on every log endpoint.
func (s *AdminLogsTestSuite) TestPathTraversalRejected() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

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
			res := s.get(cookie, path)
			res.AssertNotFound()
		}

		res, err := s.Http(s.T()).WithCookie(cookie).Delete("/admin/logs/"+target, nil)
		s.Nil(err)
		res.AssertNotFound()
	}

	// Legitimate files keep working afterwards.
	s.write("m8-fe.log", "ok\n")
	s.get(cookie, "/admin/logs/m8-fe.log").AssertOk()
}

func (s *AdminLogsTestSuite) TestGuestsRedirectedToAdminLogin() {
	res, err := s.Http(s.T()).Get("/admin/logs")
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/login", res.Headers().Get("Location"))
}

func (s *AdminLogsTestSuite) admin(name, email string) *models.Admin {
	admin := &models.Admin{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

func (s *AdminLogsTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *AdminLogsTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *AdminLogsTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
