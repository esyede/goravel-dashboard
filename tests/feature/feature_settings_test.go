package feature

import (
	"encoding/json"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type FeatureSettingsTestSuite struct {
	tests.FeatureSuite
	settings *services.SettingsService
}

func TestFeatureSettingsTestSuite(t *testing.T) {
	suite.Run(t, new(FeatureSettingsTestSuite))
}

func (s *FeatureSettingsTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.settings = services.NewSettingsService()
	s.Admin("Root", "admin@saas.test")
}

func (s *FeatureSettingsTestSuite) patch(uri string, values url.Values) string {
	res := s.PatchForm(s.AdminLogin("admin@saas.test"), uri, values.Encode())
	body := s.Content(res)
	if res.AssertStatus(303); strings.Contains(body, "has-error") {
		s.Failf("unexpected errors", body)
	}

	return body
}

// Features with settings get a Settings button; the modal is rendered from
// the registry, and features without settings have none.
func (s *FeatureSettingsTestSuite) TestModalFromTheRegistry() {
	admin := s.AdminLogin("admin@saas.test")
	page := s.Content(s.Get(admin, "/admin/features"))
	s.Contains(page, `data-feature-settings="billing"`)
	s.Contains(page, `id="feature-modal"`)
	s.NotContains(page, `data-feature-settings="impersonation"`)
	s.Get(admin, "/admin/features/impersonation/settings").AssertNotFound()
	s.Get(admin, "/admin/features/nope/settings").AssertNotFound()

	// Billing holds its own rules and lists the gateways; each gateway's
	// fields live in its own modal.
	modal := s.Content(s.Get(admin, "/admin/features/billing/settings"))
	s.Contains(modal, `name="billing__trial_days"`)
	s.Contains(modal, `value="14"`, "defaults show")
	s.NotContains(modal, "tripay__")
	s.Contains(modal, `data-gateway-settings="tripay"`)

	gateway := s.Content(s.Get(admin, "/admin/features/billing/gateways/tripay"))
	for _, name := range []string{"tripay__mode", "tripay__merchant_code", "tripay__api_key", "tripay__private_key"} {
		s.Contains(gateway, `name="`+name+`"`)
	}
	s.Contains(gateway, `hx-post="/admin/features/billing/gateways/tripay/test"`)
	s.Contains(gateway, "/api/webhooks/tripay")
	s.Get(admin, "/admin/features/billing/gateways/nope").AssertNotFound()
}

// Any gateway brings its own fields: registering one is enough for it to
// show in the Billing modal with its settings form.
func (s *FeatureSettingsTestSuite) TestAnyGatewayBringsItsSettings() {
	services.RegisterPaymentGateway(&settingsGateway{})
	defer services.UnregisterPaymentGateway("acmepay")
	admin := s.AdminLogin("admin@saas.test")

	s.Contains(s.Content(s.Get(admin, "/admin/features/billing/settings")), `data-gateway-settings="acmepay"`)
	form := s.Content(s.Get(admin, "/admin/features/billing/gateways/acmepay"))
	s.Contains(form, `name="acmepay__server_key"`)
	s.Contains(form, "Server key", "label without lang keys")
	s.NotContains(form, "/gateways/acmepay/test", "no tester, no button")

	s.PatchForm(admin, "/admin/features/billing/gateways/acmepay", "acmepay__server_key=SB-Mid-123").AssertStatus(303)
	s.Equal("SB-Mid-123", s.settings.String(nil, "acmepay.server_key"))
	s.True((&settingsGateway{}).Configured())
}

// settingsGateway is a stand-in provider with one admin field.
type settingsGateway struct{}

func (g *settingsGateway) Name() string  { return "acmepay" }
func (g *settingsGateway) Label() string { return "AcmePay" }
func (g *settingsGateway) Mode() string  { return "sandbox" }
func (g *settingsGateway) Configured() bool {
	return services.NewSettingsService().String(nil, "acmepay.server_key") != ""
}
func (g *settingsGateway) Settings() []services.SettingField {
	return []services.SettingField{{Key: "acmepay.server_key", Kind: services.KindSecret, Label: "Server key"}}
}
func (g *settingsGateway) Channels() ([]services.GatewayChannel, error) { return nil, nil }
func (g *settingsGateway) CreatePayment(services.PaymentRequest) (*services.Payment, error) {
	return nil, services.ErrGatewayRequest
}
func (g *settingsGateway) ParseCallback([]byte, func(string) string) (*services.PaymentEvent, error) {
	return nil, nil
}

// Ints are bounded, selects take their options only; a rejected save
// stores nothing.
func (s *FeatureSettingsTestSuite) TestValidation() {
	admin := s.AdminLogin("admin@saas.test")
	res := s.PatchForm(admin, "/admin/features/billing/settings", url.Values{
		"billing__trial_days": {"91"}, "billing__grace_days": {"3"}, "billing__renewal_days": {"7"},
	}.Encode())
	res.AssertStatus(422)
	s.Contains(s.Content(res), "from 0 to 90")
	s.Equal(14, s.settings.Int(nil, "billing.trial_days"))

	res = s.PatchForm(admin, "/admin/features/billing/gateways/tripay", url.Values{"tripay__mode": {"live"}}.Encode())
	res.AssertStatus(422)
	s.Contains(s.Content(res), "Invalid value.")

	s.patch("/admin/features/billing/settings", url.Values{
		"billing__trial_days": {"30"}, "billing__grace_days": {"0"}, "billing__renewal_days": {"7"},
	})
	s.Equal(30, s.settings.Int(nil, "billing.trial_days"))
	s.patch("/admin/features/billing/gateways/tripay", url.Values{"tripay__mode": {"production"}})
	s.Equal("production", services.NewTripay().Mode())
}

// Secrets are stored encrypted, never rendered back (only a hint), kept
// when the field is left empty, removable, and logged by key only.
func (s *FeatureSettingsTestSuite) TestSecretsAreWriteOnly() {
	admin := s.AdminLogin("admin@saas.test")
	s.patch("/admin/features/billing/gateways/tripay", url.Values{
		"tripay__merchant_code": {"T1234"}, "tripay__api_key": {"DEV-secret-api-key-9z8y"},
	})

	var row models.Setting
	s.Nil(facades.Orm().Query().Where("key", "tripay.api_key").FirstOrFail(&row))
	s.NotContains(string(row.Value), "DEV-secret", "stored encrypted")
	s.Equal("DEV-secret-api-key-9z8y", s.settings.String(nil, "tripay.api_key"))

	modal := s.Content(s.Get(admin, "/admin/features/billing/gateways/tripay"))
	s.NotContains(modal, "DEV-secret")
	s.Contains(modal, "••••9z8y")

	// Empty keeps it; the remove box clears it.
	base := url.Values{"tripay__merchant_code": {"T1234"}}
	s.patch("/admin/features/billing/gateways/tripay", base)
	s.Equal("DEV-secret-api-key-9z8y", s.settings.String(nil, "tripay.api_key"))
	base.Set("tripay__api_key__clear", "1")
	s.patch("/admin/features/billing/gateways/tripay", base)
	s.Equal("", s.settings.String(nil, "tripay.api_key"))

	var logs []models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "admin.feature_settings_changed").Get(&logs))
	s.NotEmpty(logs)
	for _, log := range logs {
		s.NotContains(string(log.Properties), "DEV-secret")
	}
	s.Contains(string(logs[0].Properties), "tripay.api_key")
}

// The panel's value wins; the environment variable is only the fallback
// while nothing is saved (shown "From env", still editable), and clearing
// the saved value returns to it.
func (s *FeatureSettingsTestSuite) TestDatabaseFirstEnvironmentFallback() {
	s.T().Setenv("TRIPAY_MERCHANT_CODE", "ENV-MERCHANT")
	s.T().Setenv("TRIPAY_API_KEY", "ENV-api-key-1111")
	admin := s.AdminLogin("admin@saas.test")

	s.Equal("ENV-MERCHANT", s.settings.String(nil, "tripay.merchant_code"))
	modal := s.Content(s.Get(admin, "/admin/features/billing/gateways/tripay"))
	s.Contains(modal, "TRIPAY_MERCHANT_CODE")
	s.Contains(modal, `value="ENV-MERCHANT"`)
	s.NotRegexp(`name="tripay__merchant_code"[^>]*disabled`, modal, "nothing is locked")

	s.patch("/admin/features/billing/gateways/tripay", url.Values{"tripay__merchant_code": {"DB-MERCHANT"}, "tripay__api_key": {"DB-api-key-2222"}})
	s.Equal("DB-MERCHANT", s.settings.String(nil, "tripay.merchant_code"))
	s.Equal("DB-api-key-2222", s.settings.String(nil, "tripay.api_key"))
	s.NotContains(s.Content(s.Get(admin, "/admin/features/billing/gateways/tripay")), "TRIPAY_MERCHANT_CODE", "no longer from env")

	// Removing the stored secret falls back to the environment again.
	s.patch("/admin/features/billing/gateways/tripay", url.Values{"tripay__merchant_code": {"DB-MERCHANT"}, "tripay__api_key__clear": {"1"}})
	s.Equal("ENV-api-key-1111", s.settings.String(nil, "tripay.api_key"))

	os.Unsetenv("TRIPAY_MERCHANT_CODE")
	s.Equal("DB-MERCHANT", s.settings.String(nil, "tripay.merchant_code"))
}

// Saving clears the settings cache: the new value applies at once.
func (s *FeatureSettingsTestSuite) TestSaveClearsTheCache() {
	s.Equal(4, services.DashboardNewsCount())
	s.patch("/admin/features/news/settings", url.Values{"news__dashboard_count": {"3"}})
	s.Equal(3, services.DashboardNewsCount())
}

// Feature settings drive their features.
func (s *FeatureSettingsTestSuite) TestSettingsDriveTheirFeatures() {
	s.Empty(s.settings.Update(map[string]string{"invitations.expiry_days": "2", "api.max_token_days": "30", "kyc.max_upload_mb": "1"}))
	s.Equal(48, int(services.InvitationTTL().Hours()))
	s.Equal(1<<20, services.KYCMaxFileBytes())

	owner := s.User("Ayu", "ayu@example.com")
	team, err := services.NewTeamService().CreateTeam(owner, "Acme")
	s.Require().Nil(err)
	tokens := services.NewApiTokenService()
	_, token, err := tokens.Create(owner, team, "ci", nil)
	s.Nil(err)
	s.NotNil(token.ExpiresAt, "no expiry means the longest allowed")
	s.InDelta(30, token.ExpiresAt.StdTime().Sub(carbon.Now().StdTime()).Hours()/24, 1)
	_, _, err = tokens.Create(owner, team, "ci2", carbon.NewDateTime(carbon.Now().AddDays(31)))
	s.ErrorIs(err, services.ErrTokenTooLong)
}

// The System page has the Mail and Retention cards; SMTP settings reach
// the mailer's config before each send, the environment still winning.
func (s *FeatureSettingsTestSuite) TestSystemMailAndRetention() {
	admin := s.AdminLogin("admin@saas.test")
	page := s.Content(s.Get(admin, "/admin/settings"))
	for _, name := range []string{"mail__host", "mail__password", "mail__from_address", "prune__activity_logs_days"} {
		s.Contains(page, `name="`+name+`"`)
	}
	s.Contains(page, `hx-post="/admin/settings/mail/test"`)

	form := url.Values{"name": {"SaaS"}, "default_locale": {"en"}, "signup_enabled": {"true"},
		"mail__host": {"smtp.example.com"}, "mail__port": {"587"}, "mail__username": {"mailer"}, "mail__password": {"smtp-pass-1234"},
		"mail__from_address": {"hello@example.com"}, "mail__from_name": {"Acme"},
		"prune__token_grace_hours": {"24"}, "prune__failed_jobs_days": {"30"}, "prune__activity_logs_days": {"365"}}
	s.PatchForm(admin, "/admin/settings", form.Encode()).AssertFound()
	s.Equal(365, s.settings.Int(nil, "prune.activity_logs_days"))

	// The saved values reach the mailer, over any MAIL_* fallback.
	s.T().Setenv("MAIL_HOST", "env-smtp.internal")
	smtp := services.MailSMTP()
	s.Equal("smtp.example.com", smtp.Host)
	s.Equal(587, smtp.Port)
	s.Equal("smtp-pass-1234", smtp.Password)
	s.Equal("hello@example.com", smtp.FromAddress)

	// An out-of-range value is refused and nothing is stored.
	form.Set("prune__activity_logs_days", "99999")
	s.PatchForm(admin, "/admin/settings", form.Encode()).AssertFound()
	s.Equal(365, s.settings.Int(nil, "prune.activity_logs_days"))
}

// Connect Google Drive the aaPanel way: Google's consent opens with the
// loopback redirect, the admin pastes the address it lands on, and the app
// stores the token, makes its folder and switches backups on with Google
// Drive. Only an address with this session's state is taken; the token and
// folder can never be posted through the form.
func (s *FeatureSettingsTestSuite) TestGoogleDriveConnection() {
	var made []string
	google := httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		switch {
		case r.URL.Path == "/token":
			_ = r.ParseForm()
			if r.Form.Get("grant_type") == "authorization_code" {
				s.Equal(services.GDriveRedirect, r.Form.Get("redirect_uri"))
				s.Equal("4/code", r.Form.Get("code"))
			}
			_, _ = w.Write([]byte(`{"access_token":"at","expires_in":3600,"refresh_token":"rt-1"}`))
		case r.Method == nethttp.MethodGet && r.URL.Path == "/api/files":
			if q := r.URL.Query().Get("q"); strings.Contains(q, "'root' in parents") {
				s.Contains(q, "name = 'saas_starter_backup'")
			}
			_, _ = w.Write([]byte(`{"files":[]}`))
		case r.Method == nethttp.MethodPost && r.URL.Path == "/api/files":
			var folder struct{ Name string }
			_ = json.NewDecoder(r.Body).Decode(&folder)
			made = append(made, folder.Name)
			_, _ = w.Write([]byte(`{"id":"folder-1","name":"saas_starter_backup"}`))
		default:
			w.WriteHeader(nethttp.StatusNotFound)
		}
	}))
	defer google.Close()
	token, api, upload := services.GDriveTokenURL, services.GDriveAPIURL, services.GDriveUploadURL
	services.GDriveTokenURL, services.GDriveAPIURL, services.GDriveUploadURL = google.URL+"/token", google.URL+"/api", google.URL+"/upload"
	defer func() { services.GDriveTokenURL, services.GDriveAPIURL, services.GDriveUploadURL = token, api, upload }()
	s.Empty(s.settings.Update(map[string]string{"app.name": "SaaS Starter"}))

	admin := s.AdminLogin("admin@saas.test")
	modal := s.Content(s.Get(admin, "/admin/features/backup/settings"))
	s.NotContains(modal, "gdrive__refresh_token")
	s.NotContains(modal, "gdrive__folder_id")
	s.Contains(modal, `href="#gdrive-client"`, "no OAuth client yet: the button leads to its fields")
	s.NotContains(modal, `data-gdrive-open`)
	s.Contains(modal, `id="gdrive-client" class="gdrive-part"`)
	s.NotContains(modal, `data-gdrive-guide hidden`, "no client yet: the guide is open")
	s.Contains(modal, "data-gdrive-guide", "the steps to make the OAuth client")
	s.Contains(modal, "https://console.cloud.google.com/auth/clients/create")

	s.PatchForm(admin, "/admin/features/backup/settings",
		"backup__keep=7&gdrive__refresh_token=planted&gdrive__folder_id=planted&gdrive__oauth_client_id=cid&gdrive__oauth_client_secret=sec").AssertStatus(303)
	s.Empty(s.settings.String(nil, "gdrive.refresh_token"))
	s.Empty(s.settings.String(nil, "gdrive.folder_id"))
	modal = s.Content(s.Get(admin, "/admin/features/backup/settings"))
	s.Contains(modal, `href="/admin/settings/gdrive/connect" target="_blank"`)

	consent := s.Get(admin, "/admin/settings/gdrive/connect")
	consent.AssertFound()
	location, err := url.Parse(consent.Headers().Get("Location"))
	s.Require().Nil(err)
	s.Equal("accounts.google.com", location.Host)
	s.Equal(services.GDriveRedirect, location.Query().Get("redirect_uri"))
	state := location.Query().Get("state")
	s.NotEmpty(state)

	verify := func(pasted string) testinghttp.Response {
		return s.PostForm(admin, "/admin/settings/gdrive/verify", url.Values{"gdrive_url": {pasted}}.Encode())
	}
	res := verify("http://127.0.0.1/?state=forged&code=4/code")
	res.AssertStatus(422)
	s.Contains(s.Content(res), "data-gdrive-error")
	verify("not an address").AssertStatus(422)
	s.Empty(s.settings.String(nil, "gdrive.refresh_token"))

	verify("http://127.0.0.1/?state=" + url.QueryEscape(state) + "&code=4/code&scope=https://www.googleapis.com/auth/drive.file").AssertFound()
	s.Equal("rt-1", s.settings.String(nil, "gdrive.refresh_token"))
	s.Equal("folder-1", s.settings.String(nil, "gdrive.folder_id"))
	s.Equal([]string{"saas_starter_backup", "backups", "blobs"}, made, "the backup folders are made once, at connect")
	s.Equal("gdrive", s.settings.String(nil, "backup.disk"))
	s.True(services.FeatureEnabled(nil, services.FeatureBackup))
	verify("http://127.0.0.1/?state=" + url.QueryEscape(state) + "&code=4/code").AssertStatus(422) // a state is used once

	modal = s.Content(s.Get(admin, "/admin/features/backup/settings"))
	s.Contains(modal, "data-gdrive-connected")
	s.Contains(modal, "saas_starter_backup")
	s.Contains(modal, `data-backup-test="gdrive"`)
	s.PostForm(admin, "/admin/settings/gdrive/disconnect", "").AssertFound()
	s.Empty(s.settings.String(nil, "gdrive.refresh_token"))
	s.Empty(s.settings.String(nil, "gdrive.folder_id"))
	count, err := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", "admin.feature_settings_changed").Count()
	s.Nil(err)
	s.Equal(int64(3), count, "the form save, the connect and the disconnect")
}

// The Backup modal shows only the chosen disk's part. The S3 bucket is set
// there (AWS_* the fallback) and applies at once: the disk is built from the
// settings on each use. Saving another disk leaves the bucket's fields be.
func (s *FeatureSettingsTestSuite) TestBackupDiskSettings() {
	for _, name := range []string{"AWS_ACCESS_KEY_ID", "AWS_ACCESS_KEY_SECRET", "AWS_REGION", "AWS_BUCKET", "AWS_ENDPOINT", "AWS_USE_PATH_STYLE"} {
		s.T().Setenv(name, "")
	}
	admin := s.AdminLogin("admin@saas.test")
	modal := s.Content(s.Get(admin, "/admin/features/backup/settings"))
	s.Contains(modal, `class="backup-wizard"`)
	s.Contains(modal, `x-data="{ step: 1, disk: &#34;local&#34; }"`, "the wizard opens on the disk step")
	for _, step := range []string{"disk", "config", "test", "save"} {
		s.Contains(modal, `data-wizard-step="`+step+`"`)
	}
	s.Contains(modal, `value="local" checked`, "local is the default disk")
	s.Contains(modal, `data-backup-disk="local" x-bind:hidden`)
	s.Contains(modal, `data-backup-disk="s3" hidden`)
	s.Contains(modal, `data-backup-disk="gdrive" hidden`)
	s.Contains(modal, "backup__s3_bucket")
	s.Contains(modal, `data-backup-test="local"`)

	errs := s.Content(s.PatchForm(admin, "/admin/features/backup/settings", "backup__disk=local&backup__keep=0").AssertStatus(422))
	s.Contains(errs, `step: 4`, "a bad keep opens the save step")

	_, err := services.Disk(services.BackupS3Disk)
	s.Error(err, "no bucket yet")

	form := url.Values{
		"backup__disk": {"s3"}, "backup__keep": {"7"},
		"backup__s3_key": {"AKIA1"}, "backup__s3_secret": {"s3-secret-1"}, "backup__s3_region": {"auto"},
		"backup__s3_bucket": {"app-backups"}, "backup__s3_endpoint": {"https://acc.r2.cloudflarestorage.com/"},
	}
	s.PatchForm(admin, "/admin/features/backup/settings", form.Encode()).AssertStatus(303)
	s.Equal("s3", s.settings.String(nil, "backup.disk"))
	s.Equal("app-backups", s.settings.String(nil, "backup.s3_bucket"))
	s.Equal("s3-secret-1", s.settings.String(nil, "backup.s3_secret"))
	s.Equal("false", s.settings.String(nil, "backup.s3_path_style"), "the switch was left off")
	_, err = services.Disk(services.BackupS3Disk)
	s.NoError(err, "the saved bucket applies without a restart")

	modal = s.Content(s.Get(admin, "/admin/features/backup/settings"))
	s.Contains(modal, `data-backup-disk="s3" x-bind:hidden`)
	s.Contains(modal, `data-backup-disk="local" hidden`)

	s.PatchForm(admin, "/admin/features/backup/settings", "backup__disk=local&backup__keep=7").AssertStatus(303)
	s.Equal("local", s.settings.String(nil, "backup.disk"))
	s.Equal("app-backups", s.settings.String(nil, "backup.s3_bucket"))
	s.Equal("false", s.settings.String(nil, "backup.s3_path_style"))
}

// Test connection writes, finds and deletes a file on the bucket the form
// describes (saving nothing), and says why when the bucket refuses.
func (s *FeatureSettingsTestSuite) TestBackupDiskConnectionTest() {
	for _, name := range []string{"AWS_ACCESS_KEY_ID", "AWS_ACCESS_KEY_SECRET", "AWS_REGION", "AWS_BUCKET", "AWS_ENDPOINT", "AWS_USE_PATH_STYLE"} {
		s.T().Setenv(name, "")
	}
	var mu sync.Mutex
	objects, written := map[string]bool{}, []string{}
	bucket := httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		mu.Lock()
		defer mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/denied") {
			w.WriteHeader(nethttp.StatusForbidden)
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><Error><Code>AccessDenied</Code><Message>Access Denied</Message></Error>`))
			return
		}
		key := strings.TrimPrefix(r.URL.Path, "/app-backups/")
		switch {
		case r.Method == nethttp.MethodPut:
			objects[key] = true
			written = append(written, key)
		case r.Method == nethttp.MethodHead && !objects[key]:
			w.WriteHeader(nethttp.StatusNotFound)
		case r.Method == nethttp.MethodPost && r.URL.Query().Has("delete"):
			body, _ := io.ReadAll(r.Body)
			for k := range objects {
				if strings.Contains(string(body), "<Key>"+k+"</Key>") {
					delete(objects, k)
				}
			}
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><DeleteResult></DeleteResult>`))
		}
	}))
	defer bucket.Close()
	admin := s.AdminLogin("admin@saas.test")
	test := func(disk string, form url.Values) string {
		res := s.PostForm(admin, "/admin/features/backup/test/"+disk, form.Encode())
		res.AssertOk()
		return s.Content(res)
	}

	s.Contains(test("s3", url.Values{}), `data-test-result="fail"`, "nothing to test yet")
	form := url.Values{
		"backup__s3_key": {"AKIA1"}, "backup__s3_secret": {"s3-secret-1"}, "backup__s3_region": {"us-east-1"},
		"backup__s3_bucket": {"app-backups"}, "backup__s3_endpoint": {bucket.URL}, "backup__s3_path_style": {"true"},
	}
	s.Contains(test("s3", form), `data-test-result="ok"`)
	s.Contains(written, "backups/.connection-test")
	s.False(objects["backups/.connection-test"], "the test file is deleted")
	s.Empty(s.settings.String(nil, "backup.s3_bucket"), "a test saves nothing")

	form.Set("backup__s3_bucket", "denied")
	failed := test("s3", form)
	s.Contains(failed, `data-test-result="fail"`)
	s.Contains(failed, "AccessDenied")

	s.Contains(test("gdrive", url.Values{}), `data-test-result="fail"`, "Google Drive is not connected")
	s.Contains(test("local", url.Values{}), `data-test-result="ok"`)
	s.PostForm(admin, "/admin/features/backup/test/ftp", "").AssertNotFound()
}

// The developer's OAuth client in .env serves every installation: Connect
// works with nothing saved in the panel, and the client's guide folds away.
func (s *FeatureSettingsTestSuite) TestGoogleDriveClientFromEnvironment() {
	s.T().Setenv("GDRIVE_CLIENT_ID", "env-cid.apps.googleusercontent.com")
	s.T().Setenv("GDRIVE_CLIENT_SECRET", "GOCSPX-env")
	id, secret := services.GDriveClient()
	s.Equal("env-cid.apps.googleusercontent.com", id)
	s.Equal("GOCSPX-env", secret)

	admin := s.AdminLogin("admin@saas.test")
	modal := s.Content(s.Get(admin, "/admin/features/backup/settings"))
	s.Contains(modal, "data-gdrive-open")
	s.Contains(modal, "data-gdrive-client-set")
	s.Contains(modal, `data-gdrive-guide hidden`)
	s.Contains(modal, "GDRIVE_CLIENT_ID")

	consent := s.Get(admin, "/admin/settings/gdrive/connect")
	consent.AssertFound()
	location, err := url.Parse(consent.Headers().Get("Location"))
	s.Require().Nil(err)
	s.Equal("env-cid.apps.googleusercontent.com", location.Query().Get("client_id"))
}

// Save client in the wizard stores only the OAuth client and keeps the
// wizard open on the Google Drive settings, so Connect works right away.
func (s *FeatureSettingsTestSuite) TestGoogleDriveClientSavedFromWizard() {
	s.T().Setenv("GDRIVE_CLIENT_ID", "")
	s.T().Setenv("GDRIVE_CLIENT_SECRET", "")
	admin := s.AdminLogin("admin@saas.test")
	modal := s.Content(s.Get(admin, "/admin/features/backup/settings"))
	s.Contains(modal, `id="gdrive-client" class="gdrive-part"`, "the client is shown, not folded")
	s.Contains(modal, "data-gdrive-setup")

	form := url.Values{
		"backup__disk": {"gdrive"}, "backup__keep": {"9"},
		"gdrive__oauth_client_id": {"wiz.apps.googleusercontent.com"}, "gdrive__oauth_client_secret": {"GOCSPX-wiz"},
	}
	res := s.PostForm(admin, "/admin/features/backup/gdrive-client", form.Encode())
	res.AssertOk()
	body := s.Content(res)
	s.Contains(body, "data-gdrive-client-saved")
	s.Contains(body, "data-gdrive-open", "Connect is live")
	s.Contains(body, `step: 2, disk: &#34;gdrive&#34;`)
	s.Contains(body, `value="9"`, "the rest of the form stays as filled in")
	s.Equal("wiz.apps.googleusercontent.com", s.settings.String(nil, "gdrive.oauth_client_id"))
	s.NotEqual("gdrive", s.settings.String(nil, "backup.disk"), "only the client is saved")
	s.NotEqual("9", s.settings.String(nil, "backup.keep"))
}
