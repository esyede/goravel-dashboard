package feature

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AdminUsersListTestSuite struct {
	tests.FeatureSuite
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
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	owner := s.User("Budi", "budi@example.com")
	suspended := s.User("Citra", "citra@example.com")
	suspended.SuspendedAt = carbon.NewDateTime(carbon.Now())
	s.Nil(facades.Orm().Query().Save(suspended))

	team, err := services.NewTeamService().CreateTeam(owner, "Acme")
	s.Nil(err)
	s.NotZero(team.ID)

	body := s.Content(s.Get(cookie, "/admin/users"))
	s.Contains(body, listedEmail("budi@example.com"))
	s.Contains(body, listedEmail("citra@example.com"))
	s.Contains(body, `href="/admin/teams/`)
	s.Contains(body, `label label-danger`)
	s.Contains(body, `label label-success`)
	s.Contains(body, `data-total="2"`)
}

// M7-1: teams are inspectable in the panel (read-only).
func (s *AdminUsersListTestSuite) TestTeamsListAndDetailAreReadable() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	owner := s.User("Budi", "budi@example.com")
	team, err := services.NewTeamService().CreateTeam(owner, "Acme")
	s.Nil(err)

	list := s.Content(s.Get(cookie, "/admin/teams"))
	s.Contains(list, "<strong>Acme</strong>")
	s.Contains(list, `class="text-muted">Budi</a>`)

	// The user list carries the team link payload (M7-1).
	s.Contains(s.Content(s.Get(cookie, "/admin/users")), `href="/admin/teams/`)

	detail := s.Content(s.Get(cookie, "/admin/teams/"+strconv.FormatUint(uint64(team.ID), 10)))
	s.Contains(detail, "<title>Acme ·")
	s.Contains(detail, "<strong>Budi</strong>")

	s.Get(cookie, "/admin/teams/99999").AssertNotFound()
}

// Team search is case-insensitive and treats typed wildcards literally.
func (s *AdminUsersListTestSuite) TestTeamSearchCaseInsensitiveAndLiteral() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	_, err := services.NewTeamService().CreateTeam(s.User("Budi", "budi@example.com"), "Acme 50%")
	s.Nil(err)
	_, err = services.NewTeamService().CreateTeam(s.User("Citra", "citra@example.com"), "Acme 500")
	s.Nil(err)

	byCase := s.Content(s.Get(cookie, "/admin/teams?q=acme"))
	s.Contains(byCase, "<strong>Acme 50%</strong>")
	s.Contains(byCase, "<strong>Acme 500</strong>")

	literal := s.Content(s.Get(cookie, "/admin/teams?q=50%25"))
	s.Contains(literal, "<strong>Acme 50%</strong>")
	s.NotContains(literal, "<strong>Acme 500</strong>")
}

func (s *AdminUsersListTestSuite) TestSearchIsCaseInsensitiveOnNameAndEmail() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	s.User("Budi Santoso", "budi@example.com")
	s.User("Citra", "citra@example.com")

	byName := s.Content(s.Get(cookie, "/admin/users?q=BUDI"))
	s.Contains(byName, listedEmail("budi@example.com"))
	s.NotContains(byName, listedEmail("citra@example.com"))

	byEmail := s.Content(s.Get(cookie, "/admin/users?q=CITRA%40"))
	s.NotContains(byEmail, listedEmail("budi@example.com"))
	s.Contains(byEmail, listedEmail("citra@example.com"))
}

func (s *AdminUsersListTestSuite) TestStatusFilter() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	s.User("Budi", "budi@example.com")
	suspended := s.User("Citra", "citra@example.com")
	suspended.SuspendedAt = carbon.NewDateTime(carbon.Now())
	s.Nil(facades.Orm().Query().Save(suspended))

	active := s.Content(s.Get(cookie, "/admin/users?status=active"))
	s.Contains(active, listedEmail("budi@example.com"))
	s.NotContains(active, listedEmail("citra@example.com"))

	filtered := s.Content(s.Get(cookie, "/admin/users?status=suspended"))
	s.NotContains(filtered, listedEmail("budi@example.com"))
	s.Contains(filtered, listedEmail("citra@example.com"))
}

func (s *AdminUsersListTestSuite) TestPagination() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	for i := 0; i < 30; i++ {
		s.User("User "+strconv.Itoa(i), "user"+strconv.Itoa(i)+"@example.com")
	}

	first := s.Content(s.Get(cookie, "/admin/users"))
	s.Equal(10, strings.Count(first, `data-user=`))
	s.Contains(first, `href="/admin/users?page=2"`)
	s.Contains(first, `data-total="30"`)

	second := s.Content(s.Get(cookie, "/admin/users?per_page=25&page=2"))
	s.Equal(5, strings.Count(second, `data-user=`))
	s.Contains(second, `aria-current="page">2<`)
}

func (s *AdminUsersListTestSuite) TestCSVExportStreamsFilteredSetWithoutPagination() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	for i := 0; i < 30; i++ {
		s.User("User "+strconv.Itoa(i), "user"+strconv.Itoa(i)+"@example.com")
	}
	suspended := s.User("Citra", "citra@example.com")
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
	s.Contains(csvBody, "id,name,email,status,teams,last_login_at (UTC),created_at (UTC)")
	s.Equal(31, strings.Count(csvBody, "@example.com"))

	// Filtered export only carries the matching rows.
	filtered, err := s.Http(s.T()).WithCookie(cookie).Get("/admin/users/export?status=suspended")
	s.Nil(err)
	filteredBody, err := filtered.Content()
	s.Nil(err)
	s.Contains(filteredBody, "citra@example.com")
	s.NotContains(filteredBody, "user0@example.com")

	// Each export is logged with its row count and filters, never the search text.
	s.Get(cookie, "/admin/users/export?status=suspended&q=citra%40example.com").AssertOk()
	var exports []models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "admin.users_exported").Order("id").Find(&exports))
	s.Require().Len(exports, 3)
	s.Equal("admin", exports[0].ActorType)
	s.JSONEq(`{"rows":31,"filters":{}}`, string(exports[0].Properties))
	s.JSONEq(`{"rows":1,"filters":{"status":"suspended"}}`, string(exports[1].Properties))
	s.JSONEq(`{"rows":1,"filters":{"status":"suspended","q":true}}`, string(exports[2].Properties))
}

func (s *AdminUsersListTestSuite) TestGuestsRedirectedToAdminLogin() {
	res, err := s.Http(s.T()).Get("/admin/users")
	s.Nil(err)
	res.AssertFound()
	s.Equal("/admin/login", res.Headers().Get("Location"))
}

// Users and teams filter on their created date (inclusive days, ?from=&to=).
func (s *AdminUsersListTestSuite) TestListsFilterByCreatedDateRange() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	old := s.User("Lama", "lama@example.com")
	fresh := s.User("Baru", "baru@example.com")
	backdate := carbon.NewDateTime(carbon.Parse("2020-05-10 12:00:00"))
	_, err := facades.Orm().Query().Model(&models.User{}).Where("id", old.ID).Update("created_at", backdate)
	s.Nil(err)

	inRange := s.Content(s.Get(cookie, "/admin/users?from=2020-05-01&to=2020-05-10"))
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
	s.Contains(s.Content(s.Get(cookie, "/admin/users?from=2020-05-31&to=2020-05-01")), `data-total="1"`)
	s.Contains(s.Content(s.Get(cookie, "/admin/users?from=2020-13-45")), `data-total="2"`)

	export, err := s.Get(cookie, "/admin/users/export?from=2020-05-01&to=2020-05-31").Content()
	s.Nil(err)
	s.Contains(export, "lama@example.com")
	s.NotContains(export, "baru@example.com")

	team, err := services.NewTeamService().CreateTeam(old, "Lama Team")
	s.Nil(err)
	_, err = services.NewTeamService().CreateTeam(fresh, "Baru Team")
	s.Nil(err)
	_, err = facades.Orm().Query().Model(&models.Team{}).Where("id", team.ID).Update("created_at", backdate)
	s.Nil(err)

	teams := s.Content(s.Get(cookie, "/admin/teams?from=2020-05-10&to=2020-05-10"))
	s.Contains(teams, `data-total="1"`)
	s.Contains(teams, "<strong>Lama Team</strong>")
	s.NotContains(teams, "<strong>Baru Team</strong>")
}

// Users filter on 2FA, email verification, sign-in activity and team; the
// list shows the security state.
func (s *AdminUsersListTestSuite) TestListsFilterBySecurityActivityAndTeam() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	secure := s.User("Aman", "aman@example.com")
	stale := s.User("Lama", "lama@example.com")
	s.User("Baru", "baru@example.com")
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

	onlySecure := s.Content(s.Get(cookie, "/admin/users?two_factor=on"))
	s.Contains(onlySecure, `data-total="1"`)
	s.Contains(onlySecure, listedEmail("aman@example.com"))
	s.Contains(onlySecure, `data-two-factor="true" data-verified="true"`)

	s.Contains(s.Content(s.Get(cookie, "/admin/users?two_factor=off")), `data-total="2"`)
	s.Contains(s.Content(s.Get(cookie, "/admin/users?verified=yes")), `data-total="1"`)
	s.Contains(s.Content(s.Get(cookie, "/admin/users?verified=no")), `data-total="2"`)

	// 90+ days: the stale one and the one who never signed in.
	inactive := s.Content(s.Get(cookie, "/admin/users?inactive=90"))
	s.Contains(inactive, `data-total="2"`)
	s.NotContains(inactive, listedEmail("aman@example.com"))
	never := s.Content(s.Get(cookie, "/admin/users?inactive=never"))
	s.Contains(never, `data-total="1"`)
	s.Contains(never, listedEmail("baru@example.com"))

	byTeam := s.Content(s.Get(cookie, "/admin/users?team="+strconv.FormatUint(uint64(team.ID), 10)))
	s.Contains(byTeam, `data-total="1"`)
	s.Contains(byTeam, listedEmail("lama@example.com"))

	// Unknown values are ignored.
	s.Contains(s.Content(s.Get(cookie, "/admin/users?two_factor=maybe&inactive=7")), `data-total="3"`)
}

// Teams: owner search, size filter, open invitations and the newest activity
// per team.
func (s *AdminUsersListTestSuite) TestTeamsFilterByOwnerAndSize() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	budi := s.User("Budi Santoso", "budi@example.com")
	citra := s.User("Citra", "citra@example.com")
	busy, err := services.NewTeamService().CreateTeam(budi, "Busy")
	s.Nil(err)
	_, err = services.NewTeamService().CreateTeam(citra, "Quiet")
	s.Nil(err)
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: busy.ID, UserID: s.User("Dewi", "dewi@example.com").ID, Role: services.RoleViewer}))
	s.Nil(facades.Orm().Query().Create(&models.TeamInvitation{
		TeamID: busy.ID, Email: "new@example.com", Role: services.RoleEditor, TokenHash: "x",
		InvitedBy: budi.ID, ExpiresAt: carbon.NewDateTime(carbon.Now().AddDays(3)),
	}))

	byOwner := s.Content(s.Get(cookie, "/admin/teams?q=santoso"))
	s.Contains(byOwner, `data-total="1"`)
	s.Contains(byOwner, "<strong>Busy</strong>")

	solo := s.Content(s.Get(cookie, "/admin/teams?members=solo"))
	s.Contains(solo, `data-total="1"`)
	s.Contains(solo, "<strong>Quiet</strong>")
	many := s.Content(s.Get(cookie, "/admin/teams?members=many"))
	s.Contains(many, `data-total="1"`)
	s.Contains(many, "<strong>Busy</strong>")
	// The retired projects filter is ignored, not an error.
	s.Contains(s.Content(s.Get(cookie, "/admin/teams?projects=none")), `data-total="2"`)

	all := s.Content(s.Get(cookie, "/admin/teams"))
	s.Contains(all, `<span class="label label-warning">1</span>`)
}

// Team filters never render every team: the page carries only "any" and the
// current choice; the rest comes from /admin/teams/options as the admin types.
func (s *AdminUsersListTestSuite) TestTeamFilterLoadsTeamsRemotely() {
	s.Admin("Root", "admin@saas.test")
	cookie := s.AdminLogin("admin@saas.test")

	var picked *models.Team
	for i := 1; i <= 25; i++ {
		owner := s.User(fmt.Sprintf("Owner %02d", i), fmt.Sprintf("owner%02d@example.com", i))
		team, err := services.NewTeamService().CreateTeam(owner, fmt.Sprintf("Team %02d", i))
		s.Nil(err)
		if i == 7 {
			picked = team
		}
	}

	page := s.Content(s.Get(cookie, "/admin/users"))
	s.Contains(page, `data-remote="/admin/teams/options"`)
	s.NotContains(page, ">Team 01</option>")

	filtered := s.Content(s.Get(cookie, "/admin/users?team="+strconv.FormatUint(uint64(picked.ID), 10)))
	s.Contains(filtered, ">Team 07</option>")
	s.NotContains(filtered, ">Team 08</option>")
	s.Contains(s.Content(s.Get(cookie, "/admin/activity-logs?team="+strconv.FormatUint(uint64(picked.ID), 10))), ">Team 07</option>")

	var first struct {
		Items []map[string]string `json:"items"`
		More  bool                `json:"more"`
	}
	s.Nil(json.Unmarshal([]byte(s.Content(s.Get(cookie, "/admin/teams/options"))), &first))
	s.Len(first.Items, 20)
	s.True(first.More)
	s.Equal("Team 01", first.Items[0]["label"])

	var search struct {
		Items []map[string]string `json:"items"`
		More  bool                `json:"more"`
	}
	s.Nil(json.Unmarshal([]byte(s.Content(s.Get(cookie, "/admin/teams/options?q=team+2"))), &search))
	s.Len(search.Items, 6) // Team 20–25
	s.False(search.More)

	// LIKE wildcards are literal.
	s.Contains(s.Content(s.Get(cookie, "/admin/teams/options?q=%25")), `"items":[]`)
}
