package feature

import (
	"fmt"
	"net/http"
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

// Admin feature switches: a switched-off feature closes its routes (web 404,
// API 404 envelope) without touching the others, and keeps its data.
type FeaturesTestSuite struct {
	tests.FeatureSuite
	owner  *models.User
	team   *models.Team
	member *http.Cookie
	admin  *http.Cookie
	token  string
}

func TestFeaturesTestSuite(t *testing.T) {
	suite.Run(t, new(FeaturesTestSuite))
}

func (s *FeaturesTestSuite) SetupTest() {
	s.TruncateAllTables()

	s.owner = &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Ayu", Email: "ayu@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(s.owner))
	team, err := services.NewTeamService().CreateTeam(s.owner, "Acme")
	s.Nil(err)
	s.team = team

	raw, err := services.NewAuthService().RequestMagicLink(s.owner.Email)
	s.Nil(err)
	s.member = s.sessionFrom(s.Http(s.T()).Post("/login/magic/"+raw, nil))

	s.Admin("Root", "root@example.com")
	adminRaw, err := services.NewAdminAuthService().RequestMagicLink("root@example.com")
	s.Nil(err)
	s.admin = s.sessionFrom(s.Http(s.T()).Post("/admin/login/magic/"+adminRaw, nil))

	s.token, _, err = services.NewApiTokenService().Create(s.owner, s.team, "ci", nil)
	s.Nil(err)
}

// Every feature, switched off alone: its own routes close, a route of an
// unrelated feature keeps answering.
func (s *FeaturesTestSuite) TestEachFeatureClosesOnlyItsRoutes() {
	teamURL := fmt.Sprintf("/teams/%d", s.team.ID)
	teamAPI := fmt.Sprintf("/api/v1/teams/%d", s.team.ID)
	invite, err := services.NewInvitationService().Invite(s.owner, s.team, "guest@example.com", services.RoleEditor)
	s.Nil(err)
	cases := map[string]struct {
		closed  []string // member GET routes that must 404
		api     []string // API routes that must 404
		admin   []string // admin GET routes that must 404
		stillOK string   // a member route of another feature
	}{
		services.FeatureInvitations:   {closed: []string{"/invitations/" + invite}, stillOK: "/notifications"},
		services.FeatureAPI:           {closed: []string{teamURL + "/settings/api"}, api: []string{"/api/v1/me", teamAPI + "/members"}, stillOK: "/notifications"},
		services.FeatureNotifications: {closed: []string{"/notifications"}, stillOK: teamURL + "/settings/api"},
		services.FeatureDataExport:    {closed: []string{"/settings/export"}, stillOK: "/settings/profile"},
		services.FeatureLogViewer:     {admin: []string{"/admin/logs"}, stillOK: teamURL + "/settings/api"},
		services.FeatureKYC:           {closed: []string{"/settings/kyc"}, admin: []string{"/admin/kyc"}, stillOK: "/settings/profile"},
		services.FeatureDevices:       {closed: []string{"/settings/devices"}, stillOK: "/settings/profile"},
		services.FeatureBanners:       {admin: []string{"/admin/banners", "/admin/banners/create"}, stillOK: "/news"},
		services.FeatureNews:          {closed: []string{"/news"}, admin: []string{"/admin/news", "/admin/news/create"}, stillOK: "/settings/profile"},
	}

	for key, c := range cases {
		s.switchFeature(key, false)

		for _, uri := range c.closed {
			s.Get(s.member, uri).AssertNotFound()
		}
		for _, uri := range c.api {
			res := s.api(uri)
			res.AssertNotFound()
			body, err := res.Content()
			s.Nil(err)
			s.Contains(body, `"code":"not_found"`, key)
		}
		for _, uri := range c.admin {
			s.Get(s.admin, uri).AssertNotFound()
		}
		s.Get(s.member, c.stillOK).AssertOk()

		s.switchFeature(key, true)
		for _, uri := range c.closed {
			s.True(s.Get(s.member, uri).IsSuccessful(), key+" "+uri)
		}
	}
}

// State-changing routes of a switched-off feature refuse too.
func (s *FeaturesTestSuite) TestWritesAreClosed() {
	s.switchFeature(services.FeatureAccountDeletion, false)
	res, err := s.Http(s.T()).WithCookie(s.member).Delete("/settings/profile", strings.NewReader("confirm=DELETE"))
	s.Nil(err)
	res.AssertNotFound()
	s.Nil(facades.Orm().Query().Where("id", s.owner.ID).FirstOrFail(&models.User{}))

	s.switchFeature(services.FeatureEmailChange, false)
	res, err = s.Http(s.T()).WithCookie(s.member).WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/settings/email", strings.NewReader("email=new@example.com"))
	s.Nil(err)
	res.AssertNotFound()

	s.switchFeature(services.FeatureInvitations, false)
	res, err = s.Http(s.T()).WithCookie(s.member).WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(fmt.Sprintf("/teams/%d/invitations", s.team.ID), strings.NewReader("email=b@example.com&role=editor"))
	s.Nil(err)
	res.AssertNotFound()
	count, err := facades.Orm().Query().Model(&models.TeamInvitation{}).Count()
	s.Nil(err)
	s.Equal(int64(0), count)

	s.Nil(facades.Orm().Query().Create(&models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Budi", Email: "budi@example.com", Locale: "en"}))
	var budi models.User
	s.Nil(facades.Orm().Query().Where("email", "budi@example.com").FirstOrFail(&budi))
	s.switchFeature(services.FeatureImpersonation, false)
	res, err = s.Http(s.T()).WithCookie(s.admin).Post(fmt.Sprintf("/admin/users/%d/impersonate", budi.ID), nil)
	s.Nil(err)
	res.AssertNotFound()
}

// Data survives a switch-off; nav hides the item while off.
func (s *FeaturesTestSuite) TestDataIsKeptAndNavFollows() {
	tokens := fmt.Sprintf("/teams/%d/settings/api", s.team.ID)
	dashboard := fmt.Sprintf("/teams/%d/dashboard", s.team.ID)

	// API off: the token page closes and leaves the nav; the token survives.
	s.switchFeature(services.FeatureAPI, false)
	s.Get(s.member, tokens).AssertNotFound()
	s.NotContains(s.Content(s.Get(s.member, dashboard)), `fa fa-key`) // the nav item
	body := s.Content(s.Get(s.admin, "/admin/features"))
	s.Contains(body, `id="feature-api"`)
	s.NotContains(body, `id="feature-projects"`)

	s.switchFeature(services.FeatureAPI, true)
	body = s.Content(s.Get(s.member, tokens))
	s.Contains(body, "<strong>ci</strong>")
	s.Contains(body, `fa fa-key`)

	// Notifications off: the bell and nav item disappear, nothing is stored.
	s.switchFeature(services.FeatureNotifications, false)
	body = s.Content(s.Get(s.member, dashboard))
	s.NotContains(body, "notifications-menu")
	s.NotContains(body, `href="/notifications"`)
	before, err := facades.Orm().Query().Model(&models.Notification{}).Count()
	s.Nil(err)
	invitee := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: "Citra", Email: "citra@example.com", Locale: "en"}
	s.Nil(facades.Orm().Query().Create(invitee))
	_, err = services.NewInvitationService().Invite(s.owner, s.team, invitee.Email, services.RoleEditor)
	s.Nil(err)
	after, err := facades.Orm().Query().Model(&models.Notification{}).Count()
	s.Nil(err)
	s.Equal(before, after)
}

// The admin page toggles over htmx, logs the change and returns the row.
func (s *FeaturesTestSuite) TestAdminTogglesOverHtmx() {
	page := s.Get(s.admin, "/admin/features")
	page.AssertOk()
	body := s.Content(page)
	for _, feature := range services.Features {
		s.Contains(body, `id="feature-`+feature.Key+`"`)
	}

	res, err := s.Http(s.T()).WithCookie(s.admin).WithHeader("HX-Request", "true").
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch("/admin/features/api", strings.NewReader(""))
	s.Nil(err)
	res.AssertOk()
	s.Contains(res.Headers().Get("HX-Trigger"), "Feature switched off.")
	s.Equal("admin-features-changed", res.Headers().Get("HX-Trigger-After-Swap"))
	row := s.Content(res)
	s.True(strings.HasPrefix(strings.TrimSpace(row), `<li id="feature-api"`))
	s.False(services.FeatureEnabled(nil, services.FeatureAPI))

	var log models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "admin.feature_toggled").FirstOrFail(&log))

	res, err = s.Http(s.T()).WithCookie(s.admin).WithHeader("HX-Request", "true").
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch("/admin/features/nope", strings.NewReader("enabled=true"))
	s.Nil(err)
	res.AssertNotFound()

	for _, enabled := range []bool{true, false} {
		res, err := s.Http(s.T()).WithCookie(s.admin).WithHeader("HX-Request", "true").
			WithHeader("Content-Type", "application/x-www-form-urlencoded").
			Patch("/admin/features/mcp", strings.NewReader(fmt.Sprintf("enabled=%t", enabled)))
		s.Require().NoError(err)
		res.AssertOk()
		sidebar := s.Get(s.admin, "/admin/features/sidebar")
		sidebar.AssertOk()
		body := s.Content(sidebar)
		s.Equal(enabled, strings.Contains(body, `href="/admin/mcp"`))
		s.Contains(body, `href="/admin/features" aria-current="page"`)
	}

	// Members never reach the admin pages.
	s.Get(s.member, "/admin/features").AssertFound()
	s.Get(s.member, "/admin/features/sidebar").AssertFound()
}

func (s *FeaturesTestSuite) TestOnlyHighImpactFeatureChangesDisplayConfirmation() {
	page := s.Get(s.admin, "/admin/features")
	page.AssertOk()
	s.Contains(s.Content(page), "This feature may be legally required")

	for _, change := range []struct{ feature, enabled, confirmation string }{
		{"mcp", "true", "Connected clients will lose access"},
		{"mcp", "false", "Clients with valid MCP tokens"},
		{"api", "true", "Team API requests will stop working"},
		{"banners", "false", `data-feature-confirm=""`},
	} {
		res, err := s.Http(s.T()).WithCookie(s.admin).WithHeader("HX-Request", "true").
			WithHeader("Content-Type", "application/x-www-form-urlencoded").
			Patch("/admin/features/"+change.feature, strings.NewReader("enabled="+change.enabled))
		s.Require().NoError(err)
		res.AssertOk()
		s.Contains(s.Content(res), change.confirmation)
	}
}

func (s *FeaturesTestSuite) switchFeature(key string, enabled bool) {
	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(key): fmt.Sprint(enabled)}))
}

func (s *FeaturesTestSuite) api(uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithHeader("Authorization", "Bearer "+s.token).Get(uri)
	s.Nil(err)

	return res
}

func (s *FeaturesTestSuite) sessionFrom(res testinghttp.Response, err error) *http.Cookie {
	s.Nil(err)
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}
	s.FailNow("session cookie missing")

	return nil
}
