package feature

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/tests"
)

type SettingsFlowTestSuite struct {
	tests.FeatureSuite
	auth *services.AuthService
}

func TestSettingsFlowTestSuite(t *testing.T) {
	suite.Run(t, new(SettingsFlowTestSuite))
}

func (s *SettingsFlowTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
}

func (s *SettingsFlowTestSuite) TestProfileUpdate() {
	s.User("Ayu", "ayu@example.com")
	cookie := s.MemberLogin("ayu@example.com")

	res, err := s.Http(s.T()).WithCookie(cookie).Get("/settings/profile")
	s.Nil(err)
	res.AssertOk()
	s.Contains(s.Content(res), `hx-patch="/settings/profile"`)

	form := url.Values{"name": {"Ayu Lestari"}, "locale": {"id"}}.Encode()
	updated, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch("/settings/profile", strings.NewReader(form))
	s.Nil(err)
	updated.AssertFound()
	s.Equal("/settings/profile", updated.Headers().Get("Location"))

	var user models.User
	s.Nil(facades.Orm().Query().Where("email", "ayu@example.com").FirstOrFail(&user))
	s.Equal("Ayu Lestari", user.Name)
	s.Equal("id", user.Locale)

	follow := s.Get(cookie, "/settings/profile")
	s.Contains(s.Content(follow), flashedIn("id", "settings.profile.updated"))
}

func (s *SettingsFlowTestSuite) TestEmailChangeEndToEnd() {
	user := s.User("Ayu", "ayu@example.com")
	cookie := s.MemberLogin("ayu@example.com")

	// Request: token for the new address, email untouched (I6).
	form := url.Values{"email": {"Baru@Example.com"}}.Encode()
	requested, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/settings/email", strings.NewReader(form))
	s.Nil(err)
	requested.AssertFound()

	var token models.AuthToken
	s.Nil(facades.Orm().Query().Where("purpose", services.PurposeEmailChange).FirstOrFail(&token))
	s.Equal("baru@example.com", token.Email)
	s.NotNil(token.UserID)
	s.Equal(user.ID, *token.UserID)

	var check models.User
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&check))
	s.Equal("ayu@example.com", check.Email)

	// Reject an address owned by someone else.
	s.User("Citra", "citra@example.com")
	taken, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post("/settings/email", strings.NewReader(url.Values{"email": {"citra@example.com"}}.Encode()))
	s.Nil(err)
	taken.AssertFound()

	followTaken := s.Get(cookie, "/settings/profile")
	s.Contains(s.Content(followTaken), flashed("auth.email_change.taken"))

	// Consume in the same browser: email + email_verified_at land (M5-1).
	verified, err := s.auth.RequestEmailChange(&check, "target@example.com")
	s.Nil(err)

	consumed, err := s.Http(s.T()).WithCookie(cookie).Post("/login/magic/"+verified, nil)
	s.Nil(err)
	consumed.AssertFound()
	s.Equal("/settings/profile", consumed.Headers().Get("Location"))

	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&check))
	s.Equal("target@example.com", check.Email)
	s.NotNil(check.EmailVerifiedAt)

	follow := s.Get(cookie, "/settings/profile")
	s.Contains(s.Content(follow), flashed("auth.email_change.changed"))
	s.Contains(s.Content(follow), "target@example.com")
}

func (s *SettingsFlowTestSuite) TestEmailChangeWrongBrowser() {
	user := s.User("Ayu", "ayu@example.com")

	raw, err := s.auth.RequestEmailChange(user, "baru@example.com")
	s.Nil(err)

	// Not logged in: the documented error (M5-1).
	consumed, err := s.Http(s.T()).Post("/login/magic/"+raw, nil)
	s.Nil(err)
	consumed.AssertFound()
	s.Equal("/login", consumed.Headers().Get("Location"))

	var session *http.Cookie
	for _, cookie := range consumed.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			session = cookie
		}
	}

	follow := s.Get(session, "/login")
	s.Contains(s.Content(follow), alerted("danger", "auth.email_change.wrong_browser"))

	// A different session is refused too, and the token stays unconsumed.
	s.User("Budi", "budi@example.com")
	cookie := s.MemberLogin("budi@example.com")
	refused, err := s.Http(s.T()).WithCookie(cookie).Post("/login/magic/"+raw, nil)
	s.Nil(err)
	refused.AssertFound()

	var check models.User
	s.Nil(facades.Orm().Query().Where("id", user.ID).FirstOrFail(&check))
	s.Equal("ayu@example.com", check.Email)

	var token models.AuthToken
	s.Nil(facades.Orm().Query().Where("token_hash", support.HashToken(raw)).FirstOrFail(&token))
	s.Nil(token.UsedAt)
}
