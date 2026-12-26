package feature

import (
	"context"
	"errors"
	"net"
	nethttp "net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/jobs"
	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

// fakeDNS answers the MX check: mx and hosts map a domain to its records;
// a domain in neither does not exist; down makes every lookup time out.
type fakeDNS struct {
	mu      sync.Mutex
	mx      map[string][]*net.MX
	hosts   map[string][]string
	down    bool
	lookups int
}

func (f *fakeDNS) lookupMX(_ context.Context, domain string) ([]*net.MX, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookups++
	if f.down {
		return nil, &net.DNSError{Err: "i/o timeout", Name: domain, IsTimeout: true}
	}
	if records, ok := f.mx[domain]; ok {
		return records, nil
	}

	return nil, &net.DNSError{Err: "no such host", Name: domain, IsNotFound: true}
}

func (f *fakeDNS) lookupHost(_ context.Context, domain string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if hosts, ok := f.hosts[domain]; ok {
		return hosts, nil
	}

	return nil, &net.DNSError{Err: "no such host", Name: domain, IsNotFound: true}
}

type LoginGuardTestSuite struct {
	tests.FeatureSuite
	dns       *fakeDNS
	savedMX   func(context.Context, string) ([]*net.MX, error)
	savedHost func(context.Context, string) ([]string, error)
}

func TestLoginGuardTestSuite(t *testing.T) {
	suite.Run(t, new(LoginGuardTestSuite))
}

func (s *LoginGuardTestSuite) SetupSuite() {
	s.savedMX, s.savedHost = services.LookupMX, services.LookupHost
}

func (s *LoginGuardTestSuite) TearDownSuite() {
	services.LookupMX, services.LookupHost = s.savedMX, s.savedHost
}

func (s *LoginGuardTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.dns = &fakeDNS{
		mx: map[string][]*net.MX{
			"example.com": {{Host: "mx.example.com.", Pref: 10}},
			"nullmx.test": {{Host: ".", Pref: 0}},
		},
		hosts: map[string][]string{"bare.test": {"192.0.2.1"}},
	}
	services.LookupMX, services.LookupHost = s.dns.lookupMX, s.dns.lookupHost
	// Only an account gets a link from the login form.
	for _, email := range []string{"ayu@example.com", "a@example.com", "a@bare.test", "a@outage.test"} {
		s.User("Member", email)
	}
}

func (s *LoginGuardTestSuite) TearDownTest() {
	facades.Config().Add("http.bot_checks", false)
}

func (s *LoginGuardTestSuite) set(values map[string]string) {
	s.Empty(services.NewSettingsService().Update(values))
}

// post sends the member login form; it returns the page it lands on.
func (s *LoginGuardTestSuite) post(cookie *nethttp.Cookie, form url.Values) string {
	res := s.PostForm(cookie, "/login/magic-link", form.Encode())
	res.AssertFound()
	if cookie == nil {
		cookie = s.SessionCookie(res.Cookies())
	}

	return s.Content(s.Get(cookie, "/login"))
}

// openForm loads the login page and returns its session.
func (s *LoginGuardTestSuite) openForm() *nethttp.Cookie {
	res := s.Get(nil, "/login")
	res.AssertOk()

	return s.SessionCookie(res.Cookies())
}

func (s *LoginGuardTestSuite) links(email string) int64 {
	count, err := facades.Orm().Query().Model(&models.AuthToken{}).Where("email", email).Count()
	s.Nil(err)

	return count
}

// A bot filling the hidden trap field is told the link went out, and no
// link is made.
func (s *LoginGuardTestSuite) TestHoneypot() {
	s.Contains(s.Content(s.Get(nil, "/login")), `name="`+services.LoginHoneypotField+`"`)

	page := s.post(nil, url.Values{"email": {"ayu@example.com"}, services.LoginHoneypotField: {"http://spam.test"}})
	s.Contains(page, "data-login-sent")
	s.Equal(int64(0), s.links("ayu@example.com"))

	page = s.post(nil, url.Values{"email": {"ayu@example.com"}, services.LoginHoneypotField: {""}})
	s.Contains(page, "data-login-sent")
	s.Equal(int64(1), s.links("ayu@example.com"))
}

// The register form has the same trap: the usual answer, no mail, no link.
func (s *LoginGuardTestSuite) TestRegisterHoneypot() {
	mails := s.QueueMails()
	s.Contains(s.Content(s.Get(nil, "/register")), `name="`+services.LoginHoneypotField+`"`)

	form := url.Values{"name": {"Bot"}, "email": {"bot@example.com"}, "terms": {"1"}, services.LoginHoneypotField: {"spam"}}
	res := s.PostForm(nil, "/register", form.Encode())
	res.AssertFound()
	s.Equal("/register", res.Headers().Get("Location"))
	s.Contains(s.Content(s.Get(s.SessionCookie(res.Cookies()), "/register")), "data-register-sent")
	s.Empty(mails())
	s.Equal(int64(0), s.links("bot@example.com"))
}

// The register form runs the same bot checks and sends a failure back to
// itself.
func (s *LoginGuardTestSuite) TestRegisterMinimumFillTime() {
	facades.Config().Add("http.bot_checks", true)
	s.set(map[string]string{"login.min_fill_seconds": "1", "login.check_mx": "false"})

	form := url.Values{"name": {"Fresh"}, "email": {"fresh@example.com"}, "terms": {"1"}}
	res := s.PostForm(nil, "/register", form.Encode())
	res.AssertFound()
	s.Equal("/register", res.Headers().Get("Location"))
	s.Contains(s.Content(s.Get(s.SessionCookie(res.Cookies()), "/register")), "faster than a person can type")
	s.Equal(int64(0), s.links("fresh@example.com"))
}

// The admin login form carries no trap field.
func (s *LoginGuardTestSuite) TestNoHoneypotOnAdminLogin() {
	s.NotContains(s.Content(s.Get(nil, "/admin/login")), services.LoginHoneypotField)
}

// A form sent before login.min_fill_seconds passed, or without the page
// ever being opened, is asked to try again; after the wait it goes out.
func (s *LoginGuardTestSuite) TestMinimumFillTime() {
	facades.Config().Add("http.bot_checks", true)
	s.set(map[string]string{"login.min_fill_seconds": "1"})
	form := url.Values{"email": {"ayu@example.com"}}

	s.Contains(s.post(nil, form), "faster than a person can type")
	s.Equal(int64(0), s.links("ayu@example.com"))

	cookie := s.openForm()
	s.Contains(s.post(cookie, form), "faster than a person can type")
	s.Equal(int64(0), s.links("ayu@example.com"))

	cookie = s.openForm()
	time.Sleep(1100 * time.Millisecond)
	s.Contains(s.post(cookie, form), "data-login-sent")
	s.Equal(int64(1), s.links("ayu@example.com"))

	// 0 switches the check off.
	s.set(map[string]string{"login.min_fill_seconds": "0"})
	s.Contains(s.post(nil, url.Values{"email": {"budi@example.com"}}), "data-login-sent")
}

// Domains that cannot take mail get an error and no link; a DNS outage
// lets the address through; answers are cached.
func (s *LoginGuardTestSuite) TestMXCheck() {
	facades.Config().Add("http.bot_checks", true)
	s.set(map[string]string{"login.min_fill_seconds": "0"})

	for _, email := range []string{"a@nullmx.test", "a@nowhere.test"} {
		page := s.post(nil, url.Values{"email": {email}})
		s.Contains(page, `id="email-error"`, email)
		s.Contains(page, "cannot receive mail", email)
		s.Equal(int64(0), s.links(email), email)
	}

	// MX records, or only an address record (RFC 5321 fallback).
	for _, email := range []string{"a@example.com", "a@bare.test"} {
		s.Contains(s.post(nil, url.Values{"email": {email}}), "data-login-sent", email)
		s.Equal(int64(1), s.links(email), email)
	}

	before := s.dns.lookups
	s.Contains(s.post(nil, url.Values{"email": {"b@example.com"}}), "data-login-sent")
	s.Contains(s.post(nil, url.Values{"email": {"b@nowhere.test"}}), `id="email-error"`)
	s.Equal(before, s.dns.lookups, "answers come from the cache")

	s.dns.down = true
	s.Contains(s.post(nil, url.Values{"email": {"a@outage.test"}}), "data-login-sent")
	s.Equal(int64(1), s.links("a@outage.test"))

	// Locally, the demo's reserved test domains pass without a lookup.
	env := facades.Config().GetString("app.env")
	facades.Config().Add("app.env", "local")
	before = s.dns.lookups
	s.Contains(s.post(nil, url.Values{"email": {"d@nowhere.test"}}), "data-login-sent")
	s.Equal(before, s.dns.lookups)
	facades.Config().Add("app.env", env)

	// Switched off: no lookups at all.
	s.set(map[string]string{"login.check_mx": "false"})
	before = s.dns.lookups
	s.Contains(s.post(nil, url.Values{"email": {"c@nullmx2.test"}}), "data-login-sent")
	s.Equal(before, s.dns.lookups)
}

// Past login.daily_cap no link goes out, for any address; the refusal is
// logged once and the admin dashboard warns.
func (s *LoginGuardTestSuite) TestDailyCap() {
	s.set(map[string]string{"login.daily_cap": "2"})
	for _, email := range []string{"b@example.com", "c@example.com", "d@example.com", "e@example.com"} {
		s.User("Member", email)
	}
	s.Contains(s.post(nil, url.Values{"email": {"a@example.com"}}), "data-login-sent")
	s.Contains(s.post(nil, url.Values{"email": {"b@example.com"}}), "data-login-sent")

	for _, email := range []string{"c@example.com", "d@example.com"} {
		page := s.post(nil, url.Values{"email": {email}})
		s.Contains(page, "data-login-sent")
		s.Equal(int64(0), s.links(email))
	}

	logged, err := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", "auth.login_mail_cap_reached").Count()
	s.Nil(err)
	s.Equal(int64(1), logged)
	s.Equal(int64(2), services.MailRefusalsToday(services.LoginMail))

	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")
	s.Contains(s.Content(s.Get(admin, "/admin/dashboard")), "data-login-cap")

	// Raising the cap lets links go out again the same day.
	s.set(map[string]string{"login.daily_cap": "0"})
	s.Contains(s.post(nil, url.Values{"email": {"e@example.com"}}), "data-login-sent")
	s.Equal(int64(0), services.MailRefusalsToday(services.LoginMail))
	s.NotContains(s.Content(s.Get(admin, "/admin/dashboard")), "data-login-cap")
}

func (s *LoginGuardTestSuite) TestSignupTrafficDoesNotSpendLoginBudgetOrRateLimit() {
	s.set(map[string]string{"login.daily_cap": "1", "login.signup_daily_cap": "1", "login.limit_ip_day": "2"})
	mails := s.QueueMails()

	first := s.PostForm(nil, "/register", url.Values{"name": {"New member"}, "email": {"new@example.com"}, "terms": {"1"}}.Encode())
	first.AssertFound()
	s.Contains(s.Content(s.Get(s.SessionCookie(first.Cookies()), "/register")), "data-register-sent")

	taken := url.Values{"name": {"Ayu"}, "email": {"ayu@example.com"}, "terms": {"1"}}
	blocked := s.PostForm(nil, "/register", taken.Encode())
	blocked.AssertFound()
	s.Contains(s.Content(s.Get(s.SessionCookie(blocked.Cookies()), "/register")), "Sign-up emails are paused")
	s.PostForm(nil, "/register", taken.Encode()).AssertTooManyRequests()

	s.Contains(s.post(nil, url.Values{"email": {"unknown@example.com"}}), "data-login-sent")
	s.Contains(s.post(nil, url.Values{"email": {"ayu@example.com"}}), "data-login-sent")
	s.Len(mails(), 2)
	s.Len(mailTo(mails(), "ayu@example.com"), 1)
	s.Empty(mailTo(mails(), "unknown@example.com"))
	s.Equal(int64(1), services.MailRefusalsToday(services.SignupMail))
	s.Equal(int64(0), services.MailRefusalsToday(services.LoginMail))

	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")
	s.Contains(s.Content(s.Get(admin, "/admin/dashboard")), "data-signup-cap")
}

// The rate limits come from the settings.
func (s *LoginGuardTestSuite) TestRateLimitsFollowSettings() {
	s.set(map[string]string{"login.limit_email_hour": "2"})
	form := url.Values{"email": {"ayu@example.com"}}.Encode()
	s.PostForm(nil, "/login/magic-link", form).AssertFound()
	s.PostForm(nil, "/login/magic-link", form).AssertFound()
	s.PostForm(nil, "/login/magic-link", form).AssertTooManyRequests()
	// Another address is unaffected.
	s.PostForm(nil, "/login/magic-link", url.Values{"email": {"budi@example.com"}}.Encode()).AssertFound()

	// A changed limit starts fresh buckets right away.
	s.set(map[string]string{"login.limit_ip_day": "3"})
	for _, email := range []string{"citra@example.com", "dewi@example.com", "eko@example.com"} {
		s.PostForm(nil, "/login/magic-link", url.Values{"email": {email}}.Encode()).AssertFound()
	}
	s.PostForm(nil, "/login/magic-link", url.Values{"email": {"fajar@example.com"}}.Encode()).AssertTooManyRequests()
}

// A suppressed address gets no link and no mail, while the visitor sees
// the usual answer.
func (s *LoginGuardTestSuite) TestSuppressedAddress() {
	s.Nil(services.NewMailSuppressionService().Add("Gone@Example.com", "550 5.1.1 no such user"))
	s.True(services.NewMailSuppressionService().Suppressed("gone@example.com"))

	s.Contains(s.post(nil, url.Values{"email": {"gone@example.com"}}), "data-login-sent")
	s.Equal(int64(0), s.links("gone@example.com"))

	// Other mail to it is dropped too.
	s.Nil(services.NewMailService().Send("mail.test", "en", "gone@example.com", nil))
}

// A permanent refusal from the mail server suppresses the address and ends
// the job without retries.
func (s *LoginGuardTestSuite) TestRecipientRejectionSuppresses() {
	jobs.OnRecipientRejected("nobody@example.com", "550 5.1.1 user unknown")
	jobs.OnRecipientRejected("nobody@example.com", "550 5.1.1 user unknown")

	var rows []models.MailSuppression
	s.Nil(facades.Orm().Query().Find(&rows))
	s.Len(rows, 1)
	s.Equal("nobody@example.com", rows[0].Email)
	s.Equal("550 5.1.1 user unknown", rows[0].Reason)

	retry, _ := (&jobs.SendMail{}).ShouldRetry(errors.New("dial"), 1, 3)
	s.True(retry, "other errors are still retried")
}

// Settings › System shows the Login protection card and saves it; the
// suppression list is linked, filtered, paged and can be emptied.
func (s *LoginGuardTestSuite) TestAdminPages() {
	s.Admin("Root", "admin@saas.test")
	admin := s.AdminLogin("admin@saas.test")

	page := s.Content(s.Get(admin, "/admin/settings"))
	s.Contains(page, "Login protection")
	s.Contains(page, `name="login__daily_cap"`)
	s.Contains(page, `name="login__check_mx"`)
	s.Contains(page, "Suppressed addresses (0)")

	// Saved from the card: numbers within bounds, and the switch turned off
	// (an unchecked box is not posted).
	form := url.Values{"name": {"SaaS"}, "default_locale": {"en"}, "signup_enabled": {"true"},
		"login__limit_email_10m": {"3"}, "login__limit_email_hour": {"6"}, "login__limit_email_day": {"12"},
		"login__limit_ip_10m": {"15"}, "login__limit_ip_day": {"80"}, "login__daily_cap": {"500"},
		"login__min_fill_seconds": {"3"}}
	s.PatchForm(admin, "/admin/settings", form.Encode()).AssertFound()
	settings := services.NewSettingsService()
	s.Equal(500, settings.Int(nil, "login.daily_cap"))
	s.Equal(3, settings.Int(nil, "login.min_fill_seconds"))
	s.False(settings.Bool(nil, "login.check_mx"))

	form.Set("login__check_mx", "true")
	form.Set("login__daily_cap", "-1")
	s.PatchForm(admin, "/admin/settings", form.Encode()).AssertFound()
	s.Equal(500, settings.Int(nil, "login.daily_cap"), "out of range is refused")
	s.False(settings.Bool(nil, "login.check_mx"), "nothing is stored on an error")

	form.Set("login__daily_cap", "500")
	s.PatchForm(admin, "/admin/settings", form.Encode()).AssertFound()
	s.True(settings.Bool(nil, "login.check_mx"))

	// A form without the card (an older page) keeps the stored switch.
	s.PatchForm(admin, "/admin/settings", url.Values{"name": {"SaaS"}, "default_locale": {"en"}, "signup_enabled": {"true"}}.Encode()).AssertFound()
	s.True(settings.Bool(nil, "login.check_mx"))

	s.Nil(services.NewMailSuppressionService().Add("one@example.com", "550 5.1.1 unknown"))
	s.Nil(services.NewMailSuppressionService().Add("two@example.com", "553 mailbox name not allowed"))

	list := s.Content(s.Get(admin, "/admin/mail-suppressions"))
	s.Contains(list, "one@example.com")
	s.Contains(list, "two@example.com")
	filtered := s.Content(s.Get(admin, "/admin/mail-suppressions?q=553"))
	s.Contains(filtered, "two@example.com")
	s.NotContains(filtered, "one@example.com")
	paged := s.Content(s.Get(admin, "/admin/mail-suppressions?per_page=10&page=1"))
	s.Contains(paged, "one@example.com")

	var row models.MailSuppression
	s.Nil(facades.Orm().Query().Where("email", "one@example.com").First(&row))
	res, err := s.Http(s.T()).WithCookie(admin).Delete("/admin/mail-suppressions/"+itoaID(row.ID), nil)
	s.Nil(err)
	res.AssertFound()
	s.False(services.NewMailSuppressionService().Suppressed("one@example.com"))
	logged, err := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", "admin.mail_suppression_removed").Count()
	s.Nil(err)
	s.Equal(int64(1), logged)

	missing, err := s.Http(s.T()).WithCookie(admin).Delete("/admin/mail-suppressions/99999", nil)
	s.Nil(err)
	missing.AssertNotFound()

	// Guests and members never reach the list.
	s.Get(nil, "/admin/mail-suppressions").AssertFound()
}
