package feature

import (
	"encoding/json"
	"fmt"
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
	s.Contains(body, listedEmail("budi@example.com"))
	s.Contains(body, listedEmail("citra@example.com"))
	s.Contains(body, `href="/admin/teams/`)
	s.Contains(body, `label dot label-danger`)
	s.Contains(body, `label dot label-success`)
	s.Contains(body, `data-total="2"`)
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
	s.Contains(list, "<strong>Acme</strong>")
	s.Contains(list, `class="text-muted">Budi</a>`)

	// The user list carries the team link payload (M7-1).
	s.Contains(s.content(s.get(cookie, "/admin/users")), `href="/admin/teams/`)

	detail := s.content(s.get(cookie, "/admin/teams/"+strconv.FormatUint(uint64(team.ID), 10)))
	s.Contains(detail, "<title>Acme ·")
	s.Contains(detail, "<strong>Website</strong>")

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
	s.Contains(byCase, "<strong>Acme 50%</strong>")
	s.Contains(byCase, "<strong>Acme 500</strong>")

	literal := s.content(s.get(cookie, "/admin/teams?q=50%25"))
	s.Contains(literal, "<strong>Acme 50%</strong>")
	s.NotContains(literal, "<strong>Acme 500</strong>")
}

func (s *AdminUsersListTestSuite) TestSearchIsCaseInsensitiveOnNameAndEmail() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	s.user("Budi Santoso", "budi@example.com")
	s.user("Citra", "citra@example.com")

	byName := s.content(s.get(cookie, "/admin/users?q=BUDI"))
	s.Contains(byName, listedEmail("budi@example.com"))
	s.NotContains(byName, listedEmail("citra@example.com"))

	byEmail := s.content(s.get(cookie, "/admin/users?q=CITRA%40"))
	s.NotContains(byEmail, listedEmail("budi@example.com"))
	s.Contains(byEmail, listedEmail("citra@example.com"))
}

func (s *AdminUsersListTestSuite) TestStatusFilter() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	s.user("Budi", "budi@example.com")
	suspended := s.user("Citra", "citra@example.com")
	suspended.SuspendedAt = carbon.NewDateTime(carbon.Now())
	s.Nil(facades.Orm().Query().Save(suspended))

	active := s.content(s.get(cookie, "/admin/users?status=active"))
	s.Contains(active, listedEmail("budi@example.com"))
	s.NotContains(active, listedEmail("citra@example.com"))

	filtered := s.content(s.get(cookie, "/admin/users?status=suspended"))
	s.NotContains(filtered, listedEmail("budi@example.com"))
	s.Contains(filtered, listedEmail("citra@example.com"))
}

func (s *AdminUsersListTestSuite) TestPagination25PerPage() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	for i := 0; i < 30; i++ {
		s.user("User "+strconv.Itoa(i), "user"+strconv.Itoa(i)+"@example.com")
	}

	first := s.content(s.get(cookie, "/admin/users"))
	s.Equal(25, strings.Count(first, `data-user=`))
	s.Contains(first, `href="/admin/users?page=2"`)
	s.Contains(first, `data-total="30"`)

	second := s.content(s.get(cookie, "/admin/users?page=2"))
	s.Equal(5, strings.Count(second, `data-user=`))
	s.Contains(second, `aria-current="page">2<`)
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

// Users and teams filter on their created date (inclusive days, ?from=&to=).
func (s *AdminUsersListTestSuite) TestListsFilterByCreatedDateRange() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	old := s.user("Lama", "lama@example.com")
	fresh := s.user("Baru", "baru@example.com")
	backdate := carbon.NewDateTime(carbon.Parse("2020-05-10 12:00:00"))
	_, err := facades.Orm().Query().Model(&models.User{}).Where("id", old.ID).Update("created_at", backdate)
	s.Nil(err)

	inRange := s.content(s.get(cookie, "/admin/users?from=2020-05-01&to=2020-05-10"))
	s.Contains(inRange, `data-total="1"`)
	s.Contains(inRange, listedEmail("lama@example.com"))
	s.NotContains(inRange, listedEmail("baru@example.com"))
	// The pager and the CSV export keep the range.
	s.Contains(inRange, `from=2020-05-01`)
	// The filter says which date it applies to, and the table shows it.
	s.Contains(inRange, `data-field="Joined"`)
	s.Contains(inRange, "Joined: 2020-05-01 – 2020-05-10")
	s.Contains(inRange, "2020-05-10 12:00")

	// A reversed range is swapped, a malformed day is ignored.
	s.Contains(s.content(s.get(cookie, "/admin/users?from=2020-05-31&to=2020-05-01")), `data-total="1"`)
	s.Contains(s.content(s.get(cookie, "/admin/users?from=2020-13-45")), `data-total="2"`)

	export, err := s.get(cookie, "/admin/users/export?from=2020-05-01&to=2020-05-31").Content()
	s.Nil(err)
	s.Contains(export, "lama@example.com")
	s.NotContains(export, "baru@example.com")

	team, err := services.NewTeamService().CreateTeam(old, "Lama Team")
	s.Nil(err)
	_, err = services.NewTeamService().CreateTeam(fresh, "Baru Team")
	s.Nil(err)
	_, err = facades.Orm().Query().Model(&models.Team{}).Where("id", team.ID).Update("created_at", backdate)
	s.Nil(err)

	teams := s.content(s.get(cookie, "/admin/teams?from=2020-05-10&to=2020-05-10"))
	s.Contains(teams, `data-total="1"`)
	s.Contains(teams, "<strong>Lama Team</strong>")
	s.NotContains(teams, "<strong>Baru Team</strong>")
}

// Users filter on 2FA, email verification, sign-in activity and team; the
// list shows the security state.
func (s *AdminUsersListTestSuite) TestListsFilterBySecurityActivityAndTeam() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	secure := s.user("Aman", "aman@example.com")
	stale := s.user("Lama", "lama@example.com")
	s.user("Baru", "baru@example.com")
	now := carbon.NewDateTime(carbon.Now())
	_, err := facades.Orm().Query().Model(&models.User{}).Where("id", secure.ID).
		Update(map[string]any{"totp_confirmed_at": now, "email_verified_at": now, "last_login_at": now})
	s.Nil(err)
	// Create the team first: it saves the user row.
	team, err := services.NewTeamService().CreateTeam(stale, "Lama Team")
	s.Nil(err)
	_, err = facades.Orm().Query().Model(&models.User{}).Where("id", stale.ID).
		Update("last_login_at", carbon.NewDateTime(carbon.Now().SubDays(120)))
	s.Nil(err)

	onlySecure := s.content(s.get(cookie, "/admin/users?two_factor=on"))
	s.Contains(onlySecure, `data-total="1"`)
	s.Contains(onlySecure, listedEmail("aman@example.com"))
	s.Contains(onlySecure, `data-two-factor="true" data-verified="true"`)

	s.Contains(s.content(s.get(cookie, "/admin/users?two_factor=off")), `data-total="2"`)
	s.Contains(s.content(s.get(cookie, "/admin/users?verified=yes")), `data-total="1"`)
	s.Contains(s.content(s.get(cookie, "/admin/users?verified=no")), `data-total="2"`)

	// 90+ days: the stale one and the one who never signed in.
	inactive := s.content(s.get(cookie, "/admin/users?inactive=90"))
	s.Contains(inactive, `data-total="2"`)
	s.NotContains(inactive, listedEmail("aman@example.com"))
	never := s.content(s.get(cookie, "/admin/users?inactive=never"))
	s.Contains(never, `data-total="1"`)
	s.Contains(never, listedEmail("baru@example.com"))

	byTeam := s.content(s.get(cookie, "/admin/users?team="+strconv.FormatUint(uint64(team.ID), 10)))
	s.Contains(byTeam, `data-total="1"`)
	s.Contains(byTeam, listedEmail("lama@example.com"))

	// Unknown values are ignored.
	s.Contains(s.content(s.get(cookie, "/admin/users?two_factor=maybe&inactive=7")), `data-total="3"`)
}

// Teams: owner search, project and size filters, open invitations and the
// newest activity per team.
func (s *AdminUsersListTestSuite) TestTeamsFilterByOwnerProjectsAndSize() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	budi := s.user("Budi Santoso", "budi@example.com")
	citra := s.user("Citra", "citra@example.com")
	busy, err := services.NewTeamService().CreateTeam(budi, "Busy")
	s.Nil(err)
	_, err = services.NewTeamService().CreateTeam(citra, "Quiet")
	s.Nil(err)
	_, err = services.NewProjectService().Create(budi, busy, "Website", "")
	s.Nil(err)
	s.Nil(facades.Orm().Query().Create(&models.TeamInvitation{
		TeamID: busy.ID, Email: "new@example.com", Role: services.RoleEditor, TokenHash: "x",
		InvitedBy: budi.ID, ExpiresAt: carbon.NewDateTime(carbon.Now().AddDays(3)),
	}))

	byOwner := s.content(s.get(cookie, "/admin/teams?q=santoso"))
	s.Contains(byOwner, `data-total="1"`)
	s.Contains(byOwner, "<strong>Busy</strong>")

	s.Contains(s.content(s.get(cookie, "/admin/teams?projects=none")), "<strong>Quiet</strong>")
	s.NotContains(s.content(s.get(cookie, "/admin/teams?projects=none")), "<strong>Busy</strong>")
	s.Contains(s.content(s.get(cookie, "/admin/teams?projects=some")), `data-total="1"`)
	s.Contains(s.content(s.get(cookie, "/admin/teams?members=solo")), `data-total="2"`)
	s.Contains(s.content(s.get(cookie, "/admin/teams?members=many")), `data-total="0"`)

	all := s.content(s.get(cookie, "/admin/teams"))
	s.Contains(all, `<span class="label label-warning">1</span>`)
}

// Team filters never render every team: the page carries only "any" and the
// current choice; the rest comes from /admin/teams/options as the admin types.
func (s *AdminUsersListTestSuite) TestTeamFilterLoadsTeamsRemotely() {
	s.admin("Root", "admin@saas.test")
	cookie := s.login("admin@saas.test")

	var picked *models.Team
	for i := 1; i <= 25; i++ {
		owner := s.user(fmt.Sprintf("Owner %02d", i), fmt.Sprintf("owner%02d@example.com", i))
		team, err := services.NewTeamService().CreateTeam(owner, fmt.Sprintf("Team %02d", i))
		s.Nil(err)
		if i == 7 {
			picked = team
		}
	}

	page := s.content(s.get(cookie, "/admin/users"))
	s.Contains(page, `data-remote="/admin/teams/options"`)
	s.NotContains(page, ">Team 01</option>")

	filtered := s.content(s.get(cookie, "/admin/users?team="+strconv.FormatUint(uint64(picked.ID), 10)))
	s.Contains(filtered, ">Team 07</option>")
	s.NotContains(filtered, ">Team 08</option>")
	s.Contains(s.content(s.get(cookie, "/admin/activity-logs?team="+strconv.FormatUint(uint64(picked.ID), 10))), ">Team 07</option>")

	var first struct {
		Items []map[string]string `json:"items"`
		More  bool                `json:"more"`
	}
	s.Nil(json.Unmarshal([]byte(s.content(s.get(cookie, "/admin/teams/options"))), &first))
	s.Len(first.Items, 20)
	s.True(first.More)
	s.Equal("Team 01", first.Items[0]["label"])

	var search struct {
		Items []map[string]string `json:"items"`
		More  bool                `json:"more"`
	}
	s.Nil(json.Unmarshal([]byte(s.content(s.get(cookie, "/admin/teams/options?q=team+2"))), &search))
	s.Len(search.Items, 6) // Team 20–25
	s.False(search.More)

	// LIKE wildcards are literal.
	s.Contains(s.content(s.get(cookie, "/admin/teams/options?q=%25")), `"items":[]`)
}
