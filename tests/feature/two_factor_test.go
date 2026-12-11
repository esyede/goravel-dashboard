package feature

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type TwoFactorTestSuite struct {
	tests.FeatureSuite
	auth      *services.AuthService
	twoFactor *services.TwoFactorService
}

func TestTwoFactorTestSuite(t *testing.T) {
	suite.Run(t, new(TwoFactorTestSuite))
}

func (s *TwoFactorTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAuthService()
	s.twoFactor = services.NewTwoFactorService()
	s.Empty(services.NewSettingsService().Update(map[string]string{"security.two_factor_enabled": "true"}))
}

// Acceptance M12-2: enable → logout → login requires the code.
func (s *TwoFactorTestSuite) TestLoginRequiresCodeAfterEnable() {
	budi := s.User("Budi", "budi@example.com")
	cookie := s.MemberLogin("budi@example.com")

	// Enable flow over HTTP: setup phase carries the secret in the flash (I5).
	s.post(cookie, "/settings/two-factor/enable", "").AssertFound()
	setup := s.Content(s.get(cookie, "/settings/two-factor"))
	secret := s.extractSecret(setup)

	// Each TOTP step is accepted once (I16): setup burns the previous step.
	code := s.code(secret, time.Now().Add(-30*time.Second))
	s.post(cookie, "/settings/two-factor/enable", url.Values{"code": {code}}.Encode()).AssertFound()

	shown := s.Content(s.get(cookie, "/settings/two-factor"))
	s.Contains(shown, `data-recovery-codes`)
	s.Contains(shown, flashed("settings.two_factor.enabled"))

	// Logged out; the next login demands the second factor. The pending_2fa
	// state travels in the session started by the consume (I16).
	raw, err := s.auth.RequestMagicLink(budi.Email)
	s.Nil(err)
	res := s.ConsumeMagic(nil, "/login/magic/"+raw)
	res.AssertFound()
	s.Equal("/login/2fa", res.Headers().Get("Location"))

	pending := s.session(res)
	s.Contains(s.Content(s.get(pending, "/login")), `action="/login/magic-link"`)

	s.get(pending, "/login/2fa").AssertOk()

	// Wrong code bounces back with a lang message.
	wrong := s.post(pending, "/login/2fa", url.Values{"code": {"000000"}}.Encode())
	wrong.AssertFound()
	s.Equal("/login/2fa", wrong.Headers().Get("Location"))

	// The right code completes the login.
	good := s.post(pending, "/login/2fa", url.Values{"code": {s.code(secret, time.Now())}}.Encode())
	good.AssertFound()
	s.Equal("/dashboard", good.Headers().Get("Location"))

	// Login rotates the session id (fixation guard): use the new cookie.
	body := s.Content(s.get(s.session(good), "/settings/profile"))
	s.Contains(body, "budi@example.com")
}

// I16: five wrong codes (login.two_factor_attempts) burn the challenge; a
// fresh magic link is needed.
func (s *TwoFactorTestSuite) TestChallengeLocksAfterTooManyAttempts() {
	budi := s.User("Budi", "budi@example.com")
	cookie := s.MemberLogin("budi@example.com")
	s.post(cookie, "/settings/two-factor/enable", "").AssertFound()
	secret := s.extractSecret(s.Content(s.get(cookie, "/settings/two-factor")))
	s.post(cookie, "/settings/two-factor/enable", url.Values{"code": {s.code(secret, time.Now().Add(-30*time.Second))}}.Encode()).AssertFound()

	raw, err := s.auth.RequestMagicLink(budi.Email)
	s.Nil(err)
	pending := s.session(s.ConsumeMagic(nil, "/login/magic/"+raw))

	for attempt := 0; attempt < 5; attempt++ {
		s.post(pending, "/login/2fa", url.Values{"code": {"000000"}}.Encode()).AssertFound()
	}

	late := s.post(pending, "/login/2fa", url.Values{"code": {s.code(secret, time.Now())}}.Encode())
	s.Equal("/login", late.Headers().Get("Location"))

	// Each wrong code is logged against the pending account, and so is the burn.
	var failed []models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "auth.2fa_failed").Find(&failed))
	s.Len(failed, 5)
	s.Equal("user", failed[0].ActorType)
	s.Equal(budi.ID, *failed[0].ActorID)
	s.NotEmpty(failed[0].IP)
	s.JSONEq(`{"method":"totp"}`, string(failed[0].Properties))
	var locked models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "auth.2fa_locked").FirstOrFail(&locked))
	s.Equal(budi.ID, *locked.ActorID)
}

// A fresh magic link resets the per-challenge counter, so the account itself
// is capped too: the 11th guess within the hour is refused whatever link or
// session it comes from.
func (s *TwoFactorTestSuite) TestGuessesAreCappedPerAccountAcrossLinks() {
	budi := s.User("Budi", "budi@example.com")
	cookie := s.MemberLogin("budi@example.com")
	s.post(cookie, "/settings/two-factor/enable", "").AssertFound()
	secret := s.extractSecret(s.Content(s.get(cookie, "/settings/two-factor")))
	s.post(cookie, "/settings/two-factor/enable", url.Values{"code": {s.code(secret, time.Now().Add(-30*time.Second))}}.Encode()).AssertFound()

	guesses := 0
	for link := 0; link < 3; link++ {
		raw, err := s.auth.RequestMagicLink(budi.Email)
		s.Nil(err)
		pending := s.session(s.ConsumeMagic(nil, "/login/magic/"+raw))
		for attempt := 0; attempt < 4 && guesses < 10; attempt++ {
			s.post(pending, "/login/2fa", url.Values{"code": {"000000"}}.Encode()).AssertFound()
			guesses++
		}
		if guesses == 10 {
			// Even the right code is refused now.
			s.post(pending, "/login/2fa", url.Values{"code": {s.code(secret, time.Now())}}.Encode()).AssertTooManyRequests()

			return
		}
	}
	s.Fail("never reached the account cap")
}

// The wrong codes one challenge allows come from Login protection.
func (s *TwoFactorTestSuite) TestWrongCodesAllowedFollowLoginProtection() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"login.two_factor_attempts": "2"}))
	pending, secret := s.pendingChallenge("budi@example.com")

	wrong := s.post(pending, "/login/2fa", url.Values{"code": {"000000"}}.Encode())
	s.Equal("/login/2fa", wrong.Headers().Get("Location"))
	s.Contains(s.Content(s.get(pending, "/login/2fa")), alerted("danger", "auth.two_factor.invalid_code"))

	s.post(pending, "/login/2fa", url.Values{"code": {"000000"}}.Encode()).AssertFound()
	late := s.post(pending, "/login/2fa", url.Values{"code": {s.code(secret, time.Now())}}.Encode())
	s.Equal("/login", late.Headers().Get("Location"))
}

// The 2FA step waits login.two_factor_minutes, then sends the visitor back
// to request a new link.
func (s *TwoFactorTestSuite) TestStepExpiresAfterItsSetting() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"login.two_factor_minutes": "2"}))
	pending, _ := s.pendingChallenge("budi@example.com")
	s.get(pending, "/login/2fa").AssertOk()

	carbon.SetTestNow(carbon.Now().AddMinutes(3))
	defer carbon.ClearTestNow()
	late := s.get(pending, "/login/2fa")
	late.AssertFound()
	s.Equal("/login", late.Headers().Get("Location"))
}

// pendingChallenge arms 2FA for a new member and opens the login challenge;
// it returns the pending session and the TOTP secret.
func (s *TwoFactorTestSuite) pendingChallenge(email string) (*http.Cookie, string) {
	s.User("Budi", email)
	cookie := s.MemberLogin(email)
	s.post(cookie, "/settings/two-factor/enable", "").AssertFound()
	secret := s.extractSecret(s.Content(s.get(cookie, "/settings/two-factor")))
	s.post(cookie, "/settings/two-factor/enable", url.Values{"code": {s.code(secret, time.Now().Add(-30*time.Second))}}.Encode()).AssertFound()

	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	return s.session(s.ConsumeMagic(nil, "/login/magic/"+raw)), secret
}

// I16: re-running setup cannot silently disarm an active 2FA.
func (s *TwoFactorTestSuite) TestSetupCannotDisarmEnabledTwoFactor() {
	budi := s.User("Budi", "budi@example.com")
	cookie := s.MemberLogin("budi@example.com")
	s.post(cookie, "/settings/two-factor/enable", "").AssertFound()
	secret := s.extractSecret(s.Content(s.get(cookie, "/settings/two-factor")))
	s.post(cookie, "/settings/two-factor/enable", url.Values{"code": {s.code(secret, time.Now().Add(-30*time.Second))}}.Encode()).AssertFound()

	s.post(cookie, "/settings/two-factor/enable", "").AssertFound()

	var fresh models.User
	s.Nil(facades.Orm().Query().Where("id", budi.ID).FirstOrFail(&fresh))
	s.NotNil(fresh.TOTPConfirmedAt)
}

// Acceptance M12-2: a recovery code works exactly once.
func (s *TwoFactorTestSuite) TestRecoveryCodeWorksOnce() {
	budi := s.User("Budi", "budi@example.com")
	codes, secret := s.enable(budi)

	raw, _ := s.auth.RequestMagicLink(budi.Email)
	res := s.ConsumeMagic(nil, "/login/magic/"+raw)
	session := s.session(res)

	form := url.Values{"code": {codes[0]}, "use_recovery": {"1"}}.Encode()
	first := s.postWith(session, "/login/2fa", form)
	first.AssertFound()
	s.Equal("/dashboard", first.Headers().Get("Location"))

	// Same code again on a fresh login is refused.
	raw2, _ := s.auth.RequestMagicLink(budi.Email)
	res2 := s.ConsumeMagic(nil, "/login/magic/"+raw2)
	session2 := s.session(res2)

	second := s.postWith(session2, "/login/2fa", url.Values{"code": {codes[0]}, "use_recovery": {"1"}}.Encode())
	second.AssertFound()
	s.Equal("/login/2fa", second.Headers().Get("Location"))
	s.Contains(s.Content(s.get(session2, "/login/2fa")), alerted("danger", "auth.two_factor.invalid_code"))
	s.NotEmpty(secret)

	var failed models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "auth.2fa_failed").FirstOrFail(&failed))
	s.JSONEq(`{"method":"recovery"}`, string(failed.Properties))
}

// Acceptance M12-2: disabling needs a valid code and logs 2fa.disabled.
func (s *TwoFactorTestSuite) TestDisableLogsAndNotifies() {
	budi := s.User("Budi", "budi@example.com")
	_, secret := s.enable(budi)
	cookie := s.loginWithCode(budi.Email, secret)

	s.post(cookie, "/settings/two-factor/disable", url.Values{"code": {"000000"}}.Encode()).AssertFound()
	body := s.Content(s.get(cookie, "/settings/two-factor"))
	s.Contains(body, flashed("auth.two_factor.invalid_code"))
	s.Contains(body, `data-two-factor="on"`)

	code := s.code(secret, time.Now().Add(30*time.Second))
	s.post(cookie, "/settings/two-factor/disable", url.Values{"code": {code}}.Encode()).AssertFound()

	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "2fa.disabled").FirstOrFail(&row))
	s.Equal("user", row.ActorType)

	var notification models.Notification
	s.Nil(facades.Orm().Query().Where("type", "security.2fa_disabled").FirstOrFail(&notification))
	s.Equal(budi.ID, notification.UserID)

	after := s.Content(s.get(cookie, "/settings/two-factor"))
	s.Contains(after, `data-two-factor="off"`)
}

// I16: a wrong confirm code keeps the same pending secret on screen.
func (s *TwoFactorTestSuite) TestWrongConfirmKeepsPendingSecret() {
	s.User("Budi", "budi@example.com")
	cookie := s.MemberLogin("budi@example.com")

	s.post(cookie, "/settings/two-factor/enable", "").AssertFound()
	secret := s.extractSecret(s.Content(s.get(cookie, "/settings/two-factor")))

	s.post(cookie, "/settings/two-factor/enable", url.Values{"code": {"000000"}}.Encode()).AssertFound()
	again := s.Content(s.get(cookie, "/settings/two-factor"))
	s.Contains(again, flashed("auth.two_factor.invalid_code"))
	s.Equal(secret, s.extractSecret(again))

	s.post(cookie, "/settings/two-factor/enable", url.Values{"code": {s.code(secret, time.Now())}}.Encode()).AssertFound()
	s.Contains(s.Content(s.get(cookie, "/settings/two-factor")), `data-recovery-codes`)
}

// Enabling logs 2fa.enabled (M12-3).
func (s *TwoFactorTestSuite) TestEnableLogs() {
	budi := s.User("Budi", "budi@example.com")
	cookie := s.MemberLogin(budi.Email)

	s.post(cookie, "/settings/two-factor/enable", "").AssertFound()
	secret := s.extractSecret(s.Content(s.get(cookie, "/settings/two-factor")))
	s.post(cookie, "/settings/two-factor/enable", url.Values{"code": {s.code(secret, time.Now().Add(-30*time.Second))}}.Encode()).AssertFound()

	var row models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "2fa.enabled").FirstOrFail(&row))
	s.Equal("user", row.ActorType)
}

func (s *TwoFactorTestSuite) enable(user *models.User) ([]string, string) {
	secret, _, err := s.twoFactor.Setup(user, user.Email)
	s.Nil(err)

	codes, err := s.twoFactor.Confirm(user, s.code(secret, time.Now().Add(-30*time.Second)))
	s.Nil(err)

	return codes, secret
}

func (s *TwoFactorTestSuite) code(secret string, at time.Time) string {
	value, err := totp.GenerateCode(secret, at)
	s.Nil(err)

	return value
}

func (s *TwoFactorTestSuite) extractSecret(body string) string {
	match := regexp.MustCompile(`data-secret>([A-Z2-7]{16,})<`).FindStringSubmatch(body)
	s.Require().NotNil(match)

	return match[1]
}

func (s *TwoFactorTestSuite) loginWithCode(email, secret string) *http.Cookie {
	raw, err := s.auth.RequestMagicLink(email)
	s.Nil(err)

	res := s.ConsumeMagic(nil, "/login/magic/"+raw)
	res.AssertFound()

	challenge := s.postWith(s.session(res), "/login/2fa", url.Values{"code": {s.code(secret, time.Now())}}.Encode())
	challenge.AssertFound()

	return s.session(challenge)
}

func (s *TwoFactorTestSuite) session(res testinghttp.Response) *http.Cookie {
	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *TwoFactorTestSuite) mustGet(cookie *http.Cookie, uri string) testinghttp.Response {
	if cookie == nil {
		res, err := s.Http(s.T()).Get(uri)
		s.Nil(err)

		return res
	}

	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *TwoFactorTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	return s.mustGet(cookie, uri)
}

func (s *TwoFactorTestSuite) post(cookie *http.Cookie, uri, form string) testinghttp.Response {
	return s.postWith(cookie, uri, form)
}

func (s *TwoFactorTestSuite) postWith(cookie *http.Cookie, uri, form string) testinghttp.Response {
	request := s.Http(s.T())
	if cookie != nil {
		request = request.WithCookie(cookie)
	}

	res, err := request.
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(uri, strings.NewReader(form))
	s.Nil(err)

	return res
}

// A setup page left open in another tab cannot replace a secret confirmed
// meanwhile: that would turn 2FA off.
func (s *TwoFactorTestSuite) TestStaleSetupPageDoesNotDisarm() {
	budi := s.User("Budi", "budi@example.com")
	firstTab, secondTab := *budi, *budi
	secret, _, err := s.twoFactor.Setup(&firstTab, budi.Email)
	s.Require().Nil(err)
	_, err = s.twoFactor.Confirm(&firstTab, s.code(secret, time.Now()))
	s.Require().Nil(err)

	_, _, err = s.twoFactor.Setup(&secondTab, budi.Email)
	s.ErrorIs(err, services.ErrTwoFactorAlreadyOn)
	var stored models.User
	s.Nil(facades.Orm().Query().Find(&stored, budi.ID))
	s.NotNil(stored.TOTPConfirmedAt)
}

// A code checked against a secret another tab replaced does not arm it.
func (s *TwoFactorTestSuite) TestCodeForAReplacedSecretDoesNotArm() {
	budi := s.User("Budi", "budi@example.com")
	firstTab, secondTab := *budi, *budi
	secret, _, err := s.twoFactor.Setup(&firstTab, budi.Email)
	s.Require().Nil(err)
	_, _, err = s.twoFactor.Setup(&secondTab, budi.Email)
	s.Require().Nil(err)

	_, err = s.twoFactor.Confirm(&firstTab, s.code(secret, time.Now()))
	s.ErrorIs(err, services.ErrTwoFactorNotPending)
	var stored models.User
	s.Nil(facades.Orm().Query().Find(&stored, budi.ID))
	s.Nil(stored.TOTPConfirmedAt)
}

// Regenerating codes from a tab loaded before 2FA was turned off in another
// one does not turn it back on.
func (s *TwoFactorTestSuite) TestRegenerateAfterDisableDoesNotRearm() {
	budi := s.User("Budi", "budi@example.com")
	_, secret := s.enable(budi)
	firstTab, secondTab := *budi, *budi

	s.Require().Nil(s.twoFactor.Disable(&firstTab, s.code(secret, time.Now())))
	_, err := s.twoFactor.RegenerateRecovery(&secondTab, s.code(secret, time.Now().Add(30*time.Second)))

	s.ErrorIs(err, services.ErrTwoFactorNotEnabled)
	var stored models.User
	s.Nil(facades.Orm().Query().Find(&stored, budi.ID))
	s.Nil(stored.TOTPConfirmedAt)
	s.Empty(stored.TOTPSecret)
}
