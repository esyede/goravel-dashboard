package feature

import (
	"encoding/json"
	"net/http"
	"net/url"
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

type ComplianceTestSuite struct {
	suite.Suite
	tests.TestCase
	auth *services.AuthService
}

func TestComplianceTestSuite(t *testing.T) {
	suite.Run(t, new(ComplianceTestSuite))
}

func (s *ComplianceTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
}

// Acceptance M13-2: export JSON contains exactly the I17 scope.
func (s *ComplianceTestSuite) TestExportBundleScope() {
	budi := s.user("Budi", "budi@example.com")
	other := s.user("Citra", "citra@example.com")
	team := s.team(other, "Acme Inc")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: team.ID, UserID: budi.ID, Role: services.RoleEditor}))

	s.Nil(facades.Orm().Query().Create(&models.TeamInvitation{
		TeamID: team.ID, Email: "budi@example.com", InvitedBy: other.ID,
		Role: services.RoleViewer, TokenHash: "hash-one",
		ExpiresAt: carbon.NewDateTime(carbon.Now()),
	}))
	s.Nil(facades.Orm().Query().Create(&models.TeamInvitation{
		TeamID: team.ID, Email: "citra@example.com", InvitedBy: other.ID,
		Role: services.RoleViewer, TokenHash: "hash-two",
		ExpiresAt: carbon.NewDateTime(carbon.Now()),
	}))

	s.Nil(facades.Orm().Query().Create(&models.Notification{
		UserID: budi.ID, Type: "invite.received", Title: "Invite", Body: "Body", Data: `{"url":"/x"}`,
	}))
	s.Nil(facades.Orm().Query().Create(&models.Notification{
		UserID: other.ID, Type: "invite.received", Title: "Other", Body: "Body",
	}))

	s.activity("user", budi.ID, "team.create")
	s.activity("user", other.ID, "project.create")
	s.activity("admin", other.ID, "admin.login")

	cookie := s.login("budi@example.com")
	res := s.get(cookie, "/settings/export")
	res.AssertOk()
	s.Contains(res.Headers().Get("Content-Disposition"), "attachment")
	s.Contains(res.Headers().Get("Content-Type"), "application/json")

	body := s.content(res)

	var bundle map[string]any
	s.Nil(json.Unmarshal([]byte(body), &bundle))

	s.ElementsMatch(
		[]string{"profile", "consents", "memberships", "invitations", "notifications", "api_tokens", "activity_logs", "kyc"},
		s.keys(bundle),
	)

	profile := bundle["profile"].(map[string]any)
	s.Equal("budi@example.com", profile["email"])
	s.NotContains(body, "totp_secret")
	s.NotContains(body, "recovery_codes")

	consents := bundle["consents"].(map[string]any)
	s.NotNil(consents["terms_accepted_at"])

	memberships := bundle["memberships"].([]any)
	s.Len(memberships, 1)
	s.Equal(team.ID, uint(memberships[0].(map[string]any)["team_id"].(float64)))

	invitations := bundle["invitations"].([]any)
	s.Len(invitations, 1)
	s.Equal("budi@example.com", invitations[0].(map[string]any)["email"])

	notifications := bundle["notifications"].([]any)
	s.Len(notifications, 1)
	s.Equal("invite.received", notifications[0].(map[string]any)["type"])

	s.Empty(bundle["api_tokens"].([]any))

	activity := bundle["activity_logs"].([]any)
	s.Len(activity, 2)
	actions := []string{
		activity[0].(map[string]any)["action"].(string),
		activity[1].(map[string]any)["action"].(string),
	}
	s.ElementsMatch([]string{"team.create", "auth.login"}, actions)
}

// Acceptance M13-2: delete leaves anonymized activity rows and no personal data.
func (s *ComplianceTestSuite) TestDeleteLeavesAnonymizedRows() {
	budi := s.user("Budi", "budi@example.com")
	other := s.user("Citra", "citra@example.com")
	team := s.team(other, "Acme Inc")
	s.Nil(facades.Orm().Query().Create(&models.TeamUser{TeamID: team.ID, UserID: budi.ID, Role: services.RoleViewer}))
	s.Nil(facades.Orm().Query().Create(&models.TeamInvitation{
		TeamID: team.ID, Email: "budi@example.com", InvitedBy: other.ID,
		Role: services.RoleViewer, TokenHash: "hash-one",
		ExpiresAt: carbon.NewDateTime(carbon.Now()),
	}))
	s.Nil(facades.Orm().Query().Create(&models.Notification{UserID: budi.ID, Type: "invite.received", Title: "t", Body: "b"}))

	s.activity("user", budi.ID, "team.create")
	s.activity("user", other.ID, "project.create")

	cookie := s.login("budi@example.com")

	// Typed confirmation is enforced server side too.
	s.del(cookie, "wrong").AssertFound()
	s.assertUser("budi@example.com", true)

	res := s.del(cookie, "DELETE")
	res.AssertFound()
	s.Equal("/login", res.Headers().Get("Location"))

	s.assertUser("budi@example.com", false)

	count, err := facades.Orm().Query().Model(&models.Notification{}).Where("user_id", budi.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), count)

	count, err = facades.Orm().Query().Model(&models.TeamInvitation{}).Where("email", "budi@example.com").Count()
	s.Nil(err)
	s.Equal(int64(0), count)

	count, err = facades.Orm().Query().Model(&models.TeamUser{}).Where("user_id", budi.ID).Count()
	s.Nil(err)
	s.Equal(int64(0), count)

	// Their activity rows survive anonymized (I17). Each lookup refetches into
	// a fresh struct (GORM reuses a populated target as query conditions).
	var mine models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "team.create").FirstOrFail(&mine))
	s.Equal("system", mine.ActorType)
	s.Nil(mine.ActorID)
	var mineProps map[string]any
	s.Nil(json.Unmarshal([]byte(mine.Properties), &mineProps))
	s.Equal(true, mineProps["anonymized"])

	// Other actors stay intact.
	var theirs models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "project.create").FirstOrFail(&theirs))
	s.Equal("user", theirs.ActorType)
	s.NotNil(theirs.ActorID)

	var deleted models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "user.deleted").Where("subject_id", budi.ID).FirstOrFail(&deleted))

	// The session is gone.
	s.get(cookie, "/settings/profile").AssertFound()
}

// M13-2: the owner-block (I9) protects self-delete too.
func (s *ComplianceTestSuite) TestDeleteBlockedWhileOwningTeams() {
	budi := s.user("Budi", "budi@example.com")
	s.team(budi, "Acme Inc")

	cookie := s.login("budi@example.com")
	s.del(cookie, "DELETE").AssertFound()

	follow := s.content(s.get(cookie, "/settings/profile"))
	s.Contains(follow, flashed("settings.profile.delete_owns_teams"))
	s.assertUser("budi@example.com", true)
}

// M13-2: export writes user.exported to the activity log.
func (s *ComplianceTestSuite) TestExportIsLogged() {
	budi := s.user("Budi", "budi@example.com")
	cookie := s.login("budi@example.com")

	s.get(cookie, "/settings/export").AssertOk()

	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "user.exported").Where("subject_id", budi.ID).FirstOrFail(&row))
}

func (s *ComplianceTestSuite) keys(bundle map[string]any) []string {
	keys := make([]string, 0, len(bundle))
	for key := range bundle {
		keys = append(keys, key)
	}

	return keys
}

func (s *ComplianceTestSuite) assertUser(email string, exists bool) {
	count, err := facades.Orm().Query().Model(&models.User{}).Where("email", email).Count()
	s.Nil(err)

	if exists {
		s.Equal(int64(1), count)
	} else {
		s.Equal(int64(0), count)
	}
}

func (s *ComplianceTestSuite) activity(actorType string, actorID uint, action string) {
	id := actorID
	row := models.ActivityLog{ActorType: actorType, ActorID: &id, Action: action, SubjectType: "user", SubjectID: &id}
	s.Nil(facades.Orm().Query().Create(&row))
}

func (s *ComplianceTestSuite) user(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

func (s *ComplianceTestSuite) team(owner *models.User, name string) *models.Team {
	team := &models.Team{Name: name, OwnerID: owner.ID}
	s.Nil(facades.Orm().Query().Create(team))

	return team
}

func (s *ComplianceTestSuite) login(email string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	return s.session(res)
}

func (s *ComplianceTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *ComplianceTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *ComplianceTestSuite) del(cookie *http.Cookie, confirm string) testinghttp.Response {
	form := url.Values{"confirm": {confirm}}.Encode()
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Delete("/settings/profile", strings.NewReader(form))
	s.Nil(err)

	return res
}

func (s *ComplianceTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
