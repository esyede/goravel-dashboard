package feature

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	nethttp "net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type PasskeyTestSuite struct {
	tests.FeatureSuite
}

func TestPasskeyTestSuite(t *testing.T) {
	suite.Run(t, new(PasskeyTestSuite))
}

func (s *PasskeyTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.Empty(services.NewSettingsService().Update(map[string]string{
		"security.two_factor_enabled": "true",
		"security.passkey_enabled":    "true",
	}))
}

// A passkey added with a current app code passes the login challenge in
// place of the code, and its use is recorded.
func (s *PasskeyTestSuite) TestAddPasskeyThenSignInWithIt() {
	budi := s.User("Budi", "budi@example.com")
	secret := s.armTwoFactor(budi)
	cookie := s.signIn(budi.Email, secret)
	key := newSoftAuthenticator(s)

	s.addPasskey(cookie, "/settings/two-factor", secret, key, "MacBook")

	var rows []models.Passkey
	s.Nil(facades.Orm().Query().Where("user_id", budi.ID).Get(&rows))
	s.Require().Len(rows, 1)
	s.Equal("MacBook", rows[0].Name)
	page := s.Content(s.Get(cookie, "/settings/two-factor"))
	s.Contains(page, `data-passkeys="1"`)
	s.Contains(page, "MacBook")

	var added models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "2fa.passkey_added").FirstOrFail(&added))

	pending := s.pendingLogin(budi.Email)
	s.Contains(s.Content(s.Get(pending, "/login/2fa")), `data-passkey-login="/login/2fa/passkey"`)

	options := s.options(s.PostForm(pending, "/login/2fa/passkey/options", ""))
	answer := key.assert(options, 1)
	res := s.PostForm(pending, "/login/2fa/passkey", url.Values{"credential": {answer}}.Encode())
	s.Equal("/dashboard", s.redirect(res))

	signedIn := s.SessionCookie(res.Cookies())
	s.Contains(s.Content(s.Get(signedIn, "/settings/profile")), budi.Email)

	var used models.Passkey
	s.Nil(facades.Orm().Query().Where("id", rows[0].ID).FirstOrFail(&used))
	s.NotNil(used.LastUsedAt)
}

// A session alone cannot add a factor: the options need a valid app code.
func (s *PasskeyTestSuite) TestAddingNeedsCurrentCode() {
	budi := s.User("Budi", "budi@example.com")
	cookie := s.signIn(budi.Email, s.armTwoFactor(budi))

	res := s.PostForm(cookie, "/settings/two-factor/passkeys/options", url.Values{"code": {"000000"}}.Encode())
	res.AssertStatus(nethttp.StatusUnprocessableEntity)
	s.Contains(s.Content(res), `"error"`)

	// Without options in the session the finish step stores nothing.
	key := newSoftAuthenticator(s)
	forged := key.attest(map[string]any{"publicKey": map[string]any{"challenge": "AAAA", "rp": map[string]any{"id": "localhost"}}})
	s.PostForm(cookie, "/settings/two-factor/passkeys", url.Values{"credential": {forged}}.Encode()).AssertOk()

	count, _ := facades.Orm().Query().Model(&models.Passkey{}).Count()
	s.Zero(count)
}

// Off by default: no add form, and the endpoints refuse.
func (s *PasskeyTestSuite) TestSwitchedOffHidesEnrolment() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"security.passkey_enabled": "false"}))
	budi := s.User("Budi", "budi@example.com")
	secret := s.armTwoFactor(budi)
	cookie := s.signIn(budi.Email, secret)

	s.NotContains(s.Content(s.Get(cookie, "/settings/two-factor")), "data-passkey-register")
	res := s.PostForm(cookie, "/settings/two-factor/passkeys/options", url.Values{"code": {s.freshCode(secret)}}.Encode())
	res.AssertStatus(nethttp.StatusNotFound)
}

// A signature from another key fails like a wrong code.
func (s *PasskeyTestSuite) TestWrongKeyCountsAsFailedAttempt() {
	budi := s.User("Budi", "budi@example.com")
	secret := s.armTwoFactor(budi)
	cookie := s.signIn(budi.Email, secret)
	key := newSoftAuthenticator(s)
	s.addPasskey(cookie, "/settings/two-factor", secret, key, "")

	pending := s.pendingLogin(budi.Email)
	options := s.options(s.PostForm(pending, "/login/2fa/passkey/options", ""))
	impostor := newSoftAuthenticator(s)
	impostor.id = key.id
	res := s.PostForm(pending, "/login/2fa/passkey", url.Values{"credential": {impostor.assert(options, 1)}}.Encode())
	s.Equal("/login/2fa", s.redirect(res))
	s.Contains(s.Content(s.Get(pending, "/login/2fa")), alerted("danger", "auth.two_factor.passkey_failed"))

	// A replayed (already used) challenge is refused too.
	s.Equal("/login/2fa", s.redirect(s.PostForm(pending, "/login/2fa/passkey", url.Values{"credential": {key.assert(options, 2)}}.Encode())))

	var failed []models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "auth.2fa_failed").Find(&failed))
	s.Len(failed, 2)
	s.Equal(budi.ID, *failed[0].ActorID)
	s.JSONEq(`{"method":"passkey"}`, string(failed[0].Properties))
}

// Turning 2FA off drops the passkeys; removing one keeps 2FA on.
func (s *PasskeyTestSuite) TestRemoveAndDisable() {
	budi := s.User("Budi", "budi@example.com")
	secret := s.armTwoFactor(budi)
	cookie := s.signIn(budi.Email, secret)
	s.addPasskey(cookie, "/settings/two-factor", secret, newSoftAuthenticator(s), "One")
	s.addPasskey(cookie, "/settings/two-factor", secret, newSoftAuthenticator(s), "Two")

	var first models.Passkey
	s.Nil(facades.Orm().Query().Where("name", "One").FirstOrFail(&first))
	remove := "/settings/two-factor/passkeys/" + itoaID(first.ID) + "/delete"
	// A session alone removes nothing.
	s.PostForm(cookie, remove, url.Values{"code": {"000000"}}.Encode()).AssertFound()
	count, _ := facades.Orm().Query().Model(&models.Passkey{}).Where("user_id", budi.ID).Count()
	s.Equal(int64(2), count)
	s.PostForm(cookie, remove, url.Values{"code": {s.freshCode(secret)}}.Encode()).AssertFound()
	count, _ = facades.Orm().Query().Model(&models.Passkey{}).Where("user_id", budi.ID).Count()
	s.Equal(int64(1), count)

	// Someone else's passkey id is not found.
	other := s.User("Ani", "ani@example.com")
	otherSecret := s.armTwoFactor(other)
	otherCookie := s.signIn(other.Email, otherSecret)
	var second models.Passkey
	s.Nil(facades.Orm().Query().Where("name", "Two").FirstOrFail(&second))
	s.PostForm(otherCookie, "/settings/two-factor/passkeys/"+itoaID(second.ID)+"/delete", url.Values{"code": {s.freshCode(otherSecret)}}.Encode()).AssertFound()
	count, _ = facades.Orm().Query().Model(&models.Passkey{}).Where("user_id", budi.ID).Count()
	s.Equal(int64(1), count)

	s.PostForm(cookie, "/settings/two-factor/disable", url.Values{"code": {s.freshCode(secret)}}.Encode()).AssertFound()
	count, _ = facades.Orm().Query().Model(&models.Passkey{}).Where("user_id", budi.ID).Count()
	s.Zero(count)
}

// Admins add passkeys on their own 2FA page and use them at the challenge.
func (s *PasskeyTestSuite) TestAdminPasskey() {
	admin := s.Admin("Root", "root@example.com")
	secret, _, err := services.NewTwoFactorService().Setup(admin, admin.Email)
	s.Nil(err)
	_, err = services.NewTwoFactorService().Confirm(admin, s.code(secret, time.Now().Add(-30*time.Second)))
	s.Nil(err)

	raw, err := services.NewAdminAuthService().RequestMagicLink(admin.Email)
	s.Nil(err)
	pending := s.SessionCookie(s.ConsumeMagic(nil, "/admin/login/magic/"+raw).Cookies())
	res := s.PostForm(pending, "/login/2fa", url.Values{"code": {s.freshCode(secret)}}.Encode())
	s.Equal("/admin/dashboard", res.Headers().Get("Location"))
	cookie := s.SessionCookie(res.Cookies())

	key := newSoftAuthenticator(s)
	s.addPasskey(cookie, "/admin/settings/two-factor", secret, key, "YubiKey")
	count, _ := facades.Orm().Query().Model(&models.Passkey{}).Where("admin_id", admin.ID).Count()
	s.Equal(int64(1), count)

	// It works during maintenance too (I13), for a pending admin only.
	s.Empty(services.NewSettingsService().Update(map[string]string{"app.maintenance": "true"}))
	s.PostForm(nil, "/login/2fa/passkey/options", "").AssertStatus(nethttp.StatusServiceUnavailable)

	raw, err = services.NewAdminAuthService().RequestMagicLink(admin.Email)
	s.Nil(err)
	pending = s.SessionCookie(s.ConsumeMagic(nil, "/admin/login/magic/"+raw).Cookies())
	options := s.options(s.PostForm(pending, "/login/2fa/passkey/options", ""))
	login := s.PostForm(pending, "/login/2fa/passkey", url.Values{"credential": {key.assert(options, 1)}}.Encode())
	s.Equal("/admin/dashboard", s.redirect(login))
}

// The admin switch is cleared with 2FA itself.
func (s *PasskeyTestSuite) TestSwitchFollowsTwoFactor() {
	s.Admin("Root", "root@example.com")
	cookie := s.AdminLogin("root@example.com")

	s.PatchForm(cookie, "/admin/settings", url.Values{"name": {"App"}, "default_locale": {"en"}, "passkey_enabled": {"true"}}.Encode()).AssertFound()
	s.False(services.NewSettingsService().Bool(nil, "security.passkey_enabled"))

	s.PatchForm(cookie, "/admin/settings", url.Values{"name": {"App"}, "default_locale": {"en"}, "two_factor_enabled": {"true"}, "passkey_enabled": {"true"}}.Encode()).AssertFound()
	s.True(services.NewSettingsService().Bool(nil, "security.passkey_enabled"))
}

func (s *PasskeyTestSuite) armTwoFactor(user *models.User) string {
	twoFactor := services.NewTwoFactorService()
	secret, _, err := twoFactor.Setup(user, user.Email)
	s.Require().Nil(err)
	_, err = twoFactor.Confirm(user, s.code(secret, time.Now().Add(-30*time.Second)))
	s.Require().Nil(err)

	return secret
}

// addPasskey runs the add ceremony.
func (s *PasskeyTestSuite) addPasskey(cookie *nethttp.Cookie, base, secret string, key *softAuthenticator, name string) {
	res := s.PostForm(cookie, base+"/passkeys/options", url.Values{"code": {s.freshCode(secret)}}.Encode())
	res.AssertOk()
	store := s.PostForm(cookie, base+"/passkeys", url.Values{"credential": {key.attest(s.options(res))}, "name": {name}}.Encode())
	s.Equal(base, s.redirect(store))
}

// freshCode is the current app code with the burnt step forgotten, so one
// test can spend more codes than the ±1 step window holds.
func (s *PasskeyTestSuite) freshCode(secret string) string {
	for _, table := range []string{"users", "admins"} {
		_, err := facades.Orm().Query().Exec("UPDATE " + table + " SET totp_last_step = 0")
		s.Require().Nil(err)
	}

	return s.code(secret, time.Now())
}

// signIn passes the magic link and the app-code challenge.
func (s *PasskeyTestSuite) signIn(email, secret string) *nethttp.Cookie {
	res := s.PostForm(s.pendingLogin(email), "/login/2fa", url.Values{"code": {s.freshCode(secret)}}.Encode())
	s.Require().Equal("/dashboard", res.Headers().Get("Location"))

	return s.SessionCookie(res.Cookies())
}

func (s *PasskeyTestSuite) pendingLogin(email string) *nethttp.Cookie {
	raw, err := services.NewAuthService().RequestMagicLink(email)
	s.Require().Nil(err)
	res := s.ConsumeMagic(nil, "/login/magic/"+raw)
	s.Equal("/login/2fa", res.Headers().Get("Location"))

	return s.SessionCookie(res.Cookies())
}

func (s *PasskeyTestSuite) options(res testinghttp.Response) map[string]any {
	var body struct {
		Options map[string]any `json:"options"`
		Error   string         `json:"error"`
	}
	s.Require().Nil(json.Unmarshal([]byte(s.Content(res)), &body))
	s.Require().Empty(body.Error)
	s.Require().NotNil(body.Options)

	return body.Options
}

func (s *PasskeyTestSuite) redirect(res testinghttp.Response) string {
	var body struct {
		Redirect string `json:"redirect"`
	}
	s.Require().Nil(json.Unmarshal([]byte(s.Content(res)), &body))

	return body.Redirect
}

func (s *PasskeyTestSuite) code(secret string, at time.Time) string {
	value, err := totp.GenerateCode(secret, at)
	s.Require().Nil(err)

	return value
}

func itoaID(id uint) string {
	return strconv.FormatUint(uint64(id), 10)
}

// softAuthenticator is a software WebAuthn authenticator: a P-256 key with
// "none" attestation, answering for the origin of APP_URL.
type softAuthenticator struct {
	s   *PasskeyTestSuite
	key *ecdsa.PrivateKey
	id  []byte
}

func newSoftAuthenticator(s *PasskeyTestSuite) *softAuthenticator {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	s.Require().Nil(err)
	id := make([]byte, 16)
	_, _ = rand.Read(id)

	return &softAuthenticator{s: s, key: key, id: id}
}

func (a *softAuthenticator) origin() string {
	base, err := url.Parse(facades.Config().GetString("http.url", "http://localhost"))
	a.s.Require().Nil(err)

	return base.Scheme + "://" + base.Host
}

func (a *softAuthenticator) rpHash() []byte {
	base, _ := url.Parse(facades.Config().GetString("http.url", "http://localhost"))
	sum := sha256.Sum256([]byte(base.Hostname()))

	return sum[:]
}

func (a *softAuthenticator) clientData(kind string, options map[string]any) []byte {
	challenge, _ := options["publicKey"].(map[string]any)["challenge"].(string)
	data, err := json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": a.origin(), "crossOrigin": false})
	a.s.Require().Nil(err)

	return data
}

// attest answers navigator.credentials.create.
func (a *softAuthenticator) attest(options map[string]any) string {
	byteLen := 32
	x := a.key.X.FillBytes(make([]byte, byteLen))
	y := a.key.Y.FillBytes(make([]byte, byteLen))
	cose, err := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: x, -3: y})
	a.s.Require().Nil(err)

	auth := append([]byte{}, a.rpHash()...)
	auth = append(auth, 0x45) // UP | UV | AT
	auth = binary.BigEndian.AppendUint32(auth, 0)
	auth = append(auth, make([]byte, 16)...) // AAGUID
	auth = binary.BigEndian.AppendUint16(auth, uint16(len(a.id)))
	auth = append(auth, a.id...)
	auth = append(auth, cose...)

	attestation, err := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": auth})
	a.s.Require().Nil(err)

	return a.encode(map[string]any{
		"clientDataJSON":    b64(a.clientData("webauthn.create", options)),
		"attestationObject": b64(attestation),
	})
}

// assert answers navigator.credentials.get with the given sign count.
func (a *softAuthenticator) assert(options map[string]any, count uint32) string {
	auth := append([]byte{}, a.rpHash()...)
	auth = append(auth, 0x05) // UP | UV
	auth = binary.BigEndian.AppendUint32(auth, count)
	clientData := a.clientData("webauthn.get", options)
	clientHash := sha256.Sum256(clientData)
	digest := sha256.Sum256(append(append([]byte{}, auth...), clientHash[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	a.s.Require().Nil(err)

	return a.encode(map[string]any{
		"clientDataJSON":    b64(clientData),
		"authenticatorData": b64(auth),
		"signature":         b64(signature),
	})
}

func (a *softAuthenticator) encode(response map[string]any) string {
	body, err := json.Marshal(map[string]any{
		"id": b64(a.id), "rawId": b64(a.id), "type": "public-key",
		"clientExtensionResults": map[string]any{}, "response": response,
	})
	a.s.Require().Nil(err)

	return string(body)
}

func b64(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}
