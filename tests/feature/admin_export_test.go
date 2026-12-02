package feature

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AdminExportTestSuite struct {
	tests.FeatureSuite
	users  *services.AuthService
	admins *services.AdminAuthService
}

func TestAdminExportTestSuite(t *testing.T) {
	suite.Run(t, new(AdminExportTestSuite))
}

func (s *AdminExportTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.users = services.NewAuthService()
	s.admins = services.NewAdminAuthService()
}

// Acceptance M13-3: admin export matches the self export schema.
func (s *AdminExportTestSuite) TestAdminExportMatchesSelfSchema() {
	budi := s.User("Budi", "budi@example.com")

	self := s.Get(s.loginUser("budi@example.com"), "/settings/export")
	self.AssertOk()
	s.Contains(self.Headers().Get("Content-Disposition"), "attachment")

	admin := s.loginAdmin("admin@saas.test")
	export := s.post(admin, fmt.Sprintf("/admin/users/%d/export", budi.ID))
	export.AssertOk()
	s.Contains(export.Headers().Get("Content-Disposition"), "attachment")

	var selfBundle, adminBundle map[string]any
	s.Nil(json.Unmarshal([]byte(s.Content(self)), &selfBundle))
	s.Nil(json.Unmarshal([]byte(s.Content(export)), &adminBundle))

	s.ElementsMatch(s.keys(selfBundle), s.keys(adminBundle))
	s.Equal(selfBundle["profile"].(map[string]any)["email"], adminBundle["profile"].(map[string]any)["email"])

	// M13-3: both paths log user.exported.
	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "user.exported").Where("subject_id", budi.ID).FirstOrFail(&row))
}

// CSV injection: user-controlled cells never start with a live formula.
func (s *AdminExportTestSuite) TestCSVExportNeutralisesFormulas() {
	s.User(`=HYPERLINK("http://evil")`, "evil@example.com")
	admin := s.loginAdmin("admin@saas.test")

	body := s.Content(s.Get(admin, "/admin/users/export"))
	s.Contains(body, `"'=HYPERLINK(""http://evil"")"`)
}

// I17 + M14-1: tokens record their last use and the export lists their
// metadata, never the hash.
func (s *AdminExportTestSuite) TestTokenUseTrackedAndExported() {
	budi := s.User("Budi", "budi@example.com")
	team, err := services.NewTeamService().CreateTeam(budi, "Acme")
	s.Nil(err)
	raw, token, err := services.NewApiTokenService().Create(budi, team, "CI", nil)
	s.Nil(err)

	res, err := s.Http(s.T()).WithHeader("Authorization", "Bearer "+raw).Get("/api/v1/me")
	s.Nil(err)
	res.AssertOk()

	var fresh models.ApiToken
	s.Nil(facades.Orm().Query().Where("id", token.ID).FirstOrFail(&fresh))
	s.NotNil(fresh.LastUsedAt)

	export := s.Content(s.Get(s.loginUser("budi@example.com"), "/settings/export"))
	var bundle map[string]any
	s.Nil(json.Unmarshal([]byte(export), &bundle))
	tokens := bundle["api_tokens"].([]any)
	s.Require().Len(tokens, 1)
	s.Equal("CI", tokens[0].(map[string]any)["name"])
	s.NotContains(export, fresh.TokenHash)
}

// Acceptance M13-3: the admin delete path logs user.deleted.
func (s *AdminExportTestSuite) TestAdminDeleteLogsUserDeleted() {
	budi := s.User("Budi", "budi@example.com")
	admin := s.loginAdmin("admin@saas.test")

	s.Http(s.T()).WithCookie(admin).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Delete(fmt.Sprintf("/admin/users/%d", budi.ID), strings.NewReader(""))

	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "user.deleted").Where("subject_id", budi.ID).FirstOrFail(&row))
	s.Equal("admin", row.ActorType)

	count, err := facades.Orm().Query().Model(&models.User{}).Where("email", "budi@example.com").Count()
	s.Nil(err)
	s.Equal(int64(0), count)
}

func (s *AdminExportTestSuite) keys(bundle map[string]any) []string {
	keys := make([]string, 0, len(bundle))
	for key := range bundle {
		keys = append(keys, key)
	}

	return keys
}

func (s *AdminExportTestSuite) loginUser(email string) *http.Cookie {
	raw, err := s.users.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Post("/login/magic/"+raw, nil)
	s.Nil(err)
	res.AssertFound()

	return s.session(res)
}

func (s *AdminExportTestSuite) loginAdmin(email string) *http.Cookie {
	s.Nil(facades.Orm().Query().Create(&models.Admin{Name: "Root", Email: email, Locale: "en"}))

	raw, err := s.admins.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Post("/admin/login/magic/"+raw, nil)
	s.Nil(err)
	res.AssertFound()

	return s.session(res)
}

func (s *AdminExportTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *AdminExportTestSuite) post(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(uri, strings.NewReader(""))
	s.Nil(err)

	return res
}
