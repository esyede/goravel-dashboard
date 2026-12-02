package feature

import (
	"net/url"
	"os"
	"strings"
	"testing"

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

	modal := s.Content(s.Get(admin, "/admin/features/billing/settings"))
	for _, name := range []string{"billing__trial_days", "tripay__mode", "tripay__merchant_code", "tripay__api_key", "tripay__private_key"} {
		s.Contains(modal, `name="`+name+`"`)
	}
	s.Contains(modal, `hx-post="/admin/features/billing/test"`)
	s.Contains(modal, `value="14"`, "defaults show")
}

// Ints are bounded, selects take their options only; a rejected save
// stores nothing.
func (s *FeatureSettingsTestSuite) TestValidation() {
	admin := s.AdminLogin("admin@saas.test")
	res := s.PatchForm(admin, "/admin/features/billing/settings", url.Values{
		"billing__trial_days": {"91"}, "billing__grace_days": {"3"}, "billing__renewal_days": {"7"}, "tripay__mode": {"live"},
	}.Encode())
	res.AssertStatus(422)
	body := s.Content(res)
	s.Contains(body, "from 0 to 90")
	s.Contains(body, "Invalid value.")
	s.Equal(14, s.settings.Int(nil, "billing.trial_days"))

	s.patch("/admin/features/billing/settings", url.Values{
		"billing__trial_days": {"30"}, "billing__grace_days": {"0"}, "billing__renewal_days": {"7"}, "tripay__mode": {"production"},
	})
	services.ForgetSettingsCache()
	s.Equal(30, s.settings.Int(nil, "billing.trial_days"))
	s.Equal("production", services.NewTripay().Mode())
}

// Secrets are stored encrypted, never rendered back (only a hint), kept
// when the field is left empty, removable, and logged by key only.
func (s *FeatureSettingsTestSuite) TestSecretsAreWriteOnly() {
	admin := s.AdminLogin("admin@saas.test")
	s.patch("/admin/features/billing/settings", url.Values{
		"billing__trial_days": {"14"}, "billing__grace_days": {"3"}, "billing__renewal_days": {"7"}, "tripay__mode": {"sandbox"},
		"tripay__merchant_code": {"T1234"}, "tripay__api_key": {"DEV-secret-api-key-9z8y"},
	})

	var row models.Setting
	s.Nil(facades.Orm().Query().Where("key", "tripay.api_key").FirstOrFail(&row))
	s.NotContains(string(row.Value), "DEV-secret", "stored encrypted")
	s.Equal("DEV-secret-api-key-9z8y", s.settings.String(nil, "tripay.api_key"))

	modal := s.Content(s.Get(admin, "/admin/features/billing/settings"))
	s.NotContains(modal, "DEV-secret")
	s.Contains(modal, "••••9z8y")

	// Empty keeps it; the remove box clears it.
	base := url.Values{"billing__trial_days": {"14"}, "billing__grace_days": {"3"}, "billing__renewal_days": {"7"}, "tripay__mode": {"sandbox"}, "tripay__merchant_code": {"T1234"}}
	s.patch("/admin/features/billing/settings", base)
	s.Equal("DEV-secret-api-key-9z8y", s.settings.String(nil, "tripay.api_key"))
	base.Set("tripay__api_key__clear", "1")
	s.patch("/admin/features/billing/settings", base)
	s.Equal("", s.settings.String(nil, "tripay.api_key"))

	var logs []models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "admin.feature_settings_changed").Get(&logs))
	s.NotEmpty(logs)
	for _, log := range logs {
		s.NotContains(string(log.Properties), "DEV-secret")
	}
	s.Contains(string(logs[0].Properties), "tripay.api_key")
}

// A field set in the environment wins, shows locked, and a posted value
// for it is ignored.
func (s *FeatureSettingsTestSuite) TestEnvironmentWins() {
	s.T().Setenv("TRIPAY_MERCHANT_CODE", "ENV-MERCHANT")
	admin := s.AdminLogin("admin@saas.test")

	modal := s.Content(s.Get(admin, "/admin/features/billing/settings"))
	s.Contains(modal, "TRIPAY_MERCHANT_CODE")
	s.Contains(modal, `value="ENV-MERCHANT"`)

	s.patch("/admin/features/billing/settings", url.Values{
		"billing__trial_days": {"14"}, "billing__grace_days": {"3"}, "billing__renewal_days": {"7"}, "tripay__mode": {"sandbox"},
		"tripay__merchant_code": {"DB-MERCHANT"},
	})
	s.Equal("ENV-MERCHANT", s.settings.String(nil, "tripay.merchant_code"))
	exists, err := facades.Orm().Query().Model(&models.Setting{}).Where("key", "tripay.merchant_code").Exists()
	s.Nil(err)
	s.False(exists, "nothing stored for an environment-managed field")

	os.Unsetenv("TRIPAY_MERCHANT_CODE")
	s.Equal("", s.settings.String(nil, "tripay.merchant_code"))
}

// Saving clears the settings cache: the new value applies at once.
func (s *FeatureSettingsTestSuite) TestSaveClearsTheCache() {
	s.Equal(8, services.DashboardNewsCount())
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

	// Each value reaches the mailer config, unless its environment variable
	// (e.g. the developer's .env) manages it.
	services.ApplyMailSettings()
	config := facades.Config()
	expect := func(env, posted string) string {
		if value, set := services.EnvOverride(env); set {
			return value
		}
		return posted
	}
	s.Equal(expect("MAIL_HOST", "smtp.example.com"), config.GetString("mail.host"))
	s.Equal(expect("MAIL_PORT", "587"), config.GetString("mail.port"))
	s.Equal(expect("MAIL_PASSWORD", "smtp-pass-1234"), config.GetString("mail.password"))
	s.Equal(expect("MAIL_FROM_ADDRESS", "hello@example.com"), config.GetString("mail.from.address"))

	s.T().Setenv("MAIL_HOST", "env-smtp.internal")
	services.ApplyMailSettings()
	s.Equal("env-smtp.internal", config.GetString("mail.host"))

	// An out-of-range value is refused and nothing is stored.
	form.Set("prune__activity_logs_days", "99999")
	s.PatchForm(admin, "/admin/settings", form.Encode()).AssertFound()
	s.Equal(365, s.settings.Int(nil, "prune.activity_logs_days"))
}
