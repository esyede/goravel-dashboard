package feature

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AdminUsersListTestSuite struct {
	suite.Suite
	tests.TestCase
	auth *services.AdminAuthService
}

func TestAdminUsersListTestSuite(t *testing.T) {
	suite.Run(t, new(AdminUsersListTestSuite))
}

func (s *AdminUsersListTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAdminAuthService()
}

func (s *AdminUsersListTestSuite) TestListShowsUsersWithTeamsAndStatus() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	owner := s.user("Budi", "budi@example.com")
	suspended := s.user("Citra", "citra@example.com")
	suspended.SuspendedAt = carbon.NewDateTime(carbon.Now())
	s.Nil(facades.Orm().Query().Save(suspended))

	team, err := services.NewTeamService().CreateTeam(owner, "Acme")
	s.Nil(err)
	s.NotZero(team.ID)

	body := s.content(s.get(cookie, "/admin/users"))
	s.Contains(body, `"email":"budi@example.com"`)
	s.Contains(body, `"email":"citra@example.com"`)
	s.Contains(body, `"teams":1`)
	s.Contains(body, `"status":"suspended"`)
	s.Contains(body, `"status":"active"`)
	s.Contains(body, `"total":2`)
}

// M7-1: teams are inspectable in the panel (read-only).
func (s *AdminUsersListTestSuite) TestTeamsListAndDetailAreReadable() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	owner := s.user("Budi", "budi@example.com")
	team, err := services.NewTeamService().CreateTeam(owner, "Acme")
	s.Nil(err)
	_, err = services.NewProjectService().Create(owner, team, "Website", "Site")
	s.Nil(err)

	list := s.content(s.get(cookie, "/admin/teams"))
	s.Contains(list, `"name":"Acme"`)
	s.Contains(list, `"ownerName":"Budi"`)

	// The user list carries the team link payload (M7-1).
	s.Contains(s.content(s.get(cookie, "/admin/users")), `"teamList"`)

	detail := s.content(s.get(cookie, "/admin/teams/"+strconv.FormatUint(uint64(team.ID), 10)))
	s.Contains(detail, `"name":"Acme"`)
	s.Contains(detail, "Website")

	s.get(cookie, "/admin/teams/99999").AssertNotFound()
}

// Team search is case-insensitive and treats typed wildcards literally.
func (s *AdminUsersListTestSuite) TestTeamSearchCaseInsensitiveAndLiteral() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	_, err := services.NewTeamService().CreateTeam(s.user("Budi", "budi@example.com"), "Acme 50%")
	s.Nil(err)
	_, err = services.NewTeamService().CreateTeam(s.user("Citra", "citra@example.com"), "Acme 500")
	s.Nil(err)

	byCase := s.content(s.get(cookie, "/admin/teams?q=acme"))
	s.Contains(byCase, `"name":"Acme 50%"`)
	s.Contains(byCase, `"name":"Acme 500"`)

	literal := s.content(s.get(cookie, "/admin/teams?q=50%25"))
	s.Contains(literal, `"name":"Acme 50%"`)
	s.NotContains(literal, `"name":"Acme 500"`)
}

func (s *AdminUsersListTestSuite) TestSearchIsCaseInsensitiveOnNameAndEmail() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	s.user("Budi Santoso", "budi@example.com")
	s.user("Citra", "citra@example.com")

	byName := s.content(s.get(cookie, "/admin/users?q=BUDI"))
	s.Contains(byName, `"email":"budi@example.com"`)
	s.NotContains(byName, `"email":"citra@example.com"`)

	byEmail := s.content(s.get(cookie, "/admin/users?q=CITRA%40"))
	s.NotContains(byEmail, `"email":"budi@example.com"`)
	s.Contains(byEmail, `"email":"citra@example.com"`)
}

func (s *AdminUsersListTestSuite) TestStatusFilter() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	s.user("Budi", "budi@example.com")
	suspended := s.user("Citra", "citra@example.com")
	suspended.SuspendedAt = carbon.NewDateTime(carbon.Now())
	s.Nil(facades.Orm().Query().Save(suspended))

	active := s.content(s.get(cookie, "/admin/users?status=active"))
	s.Contains(active, `"email":"budi@example.com"`)
	s.NotContains(active, `"email":"citra@example.com"`)

	filtered := s.content(s.get(cookie, "/admin/users?status=suspended"))
	s.NotContains(filtered, `"email":"budi@example.com"`)
	s.Contains(filtered, `"email":"citra@example.com"`)
}

func (s *AdminUsersListTestSuite) TestPagination25PerPage() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	for i := 0; i < 30; i++ {
		s.user("User "+strconv.Itoa(i), "user"+strconv.Itoa(i)+"@example.com")
	}

	first := s.content(s.get(cookie, "/admin/users"))
	s.Equal(25, strings.Count(first, `"lastLogin":`))
	s.Contains(first, `"lastPage":2`)
	s.Contains(first, `"total":30`)

	second := s.content(s.get(cookie, "/admin/users?page=2"))
	s.Equal(5, strings.Count(second, `"lastLogin":`))
	s.Contains(second, `"page":2`)
}

func (s *AdminUsersListTestSuite) TestCSVExportStreamsFilteredSetWithoutPagination() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	for i := 0; i < 30; i++ {
		s.user("User "+strconv.Itoa(i), "user"+strconv.Itoa(i)+"@example.com")
	}
	suspended := s.user("Citra", "citra@example.com")
	suspended.SuspendedAt = carbon.NewDateTime(carbon.Now())
	s.Nil(facades.Orm().Query().Save(suspended))

	// Current filters, all rows (31 > one page).
	res, err := s.Http(s.T()).WithCookie(cookie).Get("/admin/users/export")
	s.Nil(err)
	res.AssertOk()
	s.Contains(res.Headers().Get("Content-Type"), "text/csv")
	s.Contains(res.Headers().Get("Content-Disposition"), "users.csv")

	csvBody, err := res.Content()
	s.Nil(err)
	s.Contains(csvBody, "id,name,email,status,teams,last_login_at,created_at")
	s.Equal(31, strings.Count(csvBody, "@example.com"))

	// Filtered export only carries the matching rows.
	filtered, err := s.Http(s.T()).WithCookie(cookie).Get("/admin/users/export?status=suspended")
	s.Nil(err)
	filteredBody, err := filtered.Content()
	s.Nil(err)
	s.Contains(filteredBody, "citra@example.com")
	s.NotContains(filteredBody, "user0@example.com")
}

func (s *AdminUsersListTestSuite) TestGuestsRedirectedToAdminLogin() {
	res, err := s.Http(s.T()).Get("/admin/users")
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/login", res.Headers().Get("Location"))
}

func (s *AdminUsersListTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *AdminUsersListTestSuite) admin(name, email string) *models.Admin {
	admin := &models.Admin{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

func (s *AdminUsersListTestSuite) login(email string) *http.Cookie {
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

func (s *AdminUsersListTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *AdminUsersListTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
