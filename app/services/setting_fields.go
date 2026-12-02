package services

import (
	"github.com/goravel/framework/facades"

	"goravel/app/jobs"
)

// System settings without a feature switch, shown as cards on Settings ›
// System. A value saved in the panel wins; a field's environment variable
// is only the fallback until then (older .env deployments keep working).

// MailSettings is the SMTP connection (applied before every send, so a
// change needs no restart; see ApplyMailSettings).
var MailSettings = []SettingField{
	{Key: "mail.host", Kind: KindString, Default: "127.0.0.1", Env: "MAIL_HOST"},
	{Key: "mail.port", Kind: KindInt, Default: "1025", Min: 1, Max: 65535, Env: "MAIL_PORT"}, // local SMTP catcher
	{Key: "mail.username", Kind: KindString, Env: "MAIL_USERNAME"},
	{Key: "mail.password", Kind: KindSecret, Env: "MAIL_PASSWORD"},
	{Key: "mail.from_address", Kind: KindString, Default: "noreply@saas.test", Email: true, Env: "MAIL_FROM_ADDRESS"},
	{Key: "mail.from_name", Kind: KindString, Default: "SaaS Starter", Env: "MAIL_FROM_NAME"},
}

// RetentionSettings drive app:prune (read notifications are pruned by the
// Notifications feature's own setting).
var RetentionSettings = []SettingField{
	{Key: "prune.token_grace_hours", Kind: KindInt, Default: "24", Min: 0, Max: 720, Env: "PRUNE_TOKEN_GRACE_HOURS"},
	{Key: "prune.failed_jobs_days", Kind: KindInt, Default: "30", Min: 0, Max: 3650, Env: "PRUNE_FAILED_JOBS_DAYS"},
	{Key: "prune.activity_logs_days", Kind: KindInt, Default: "0", Min: 0, Max: 3650, Env: "PRUNE_ACTIVITY_LOGS_DAYS"},
}

func init() {
	jobs.BeforeDeliver = ApplyMailSettings
}

// ApplyMailSettings copies the effective SMTP settings into the framework's
// mail config, which it reads on every send: a change saved in the admin
// panel applies to the next mail, in the web process and the queue worker
// alike (settings are cached for settings.cache_ttl).
func ApplyMailSettings() {
	settings := NewSettingsService()
	config := facades.Config()
	config.Add("mail.host", settings.String(nil, "mail.host"))
	config.Add("mail.port", settings.Int(nil, "mail.port"))
	config.Add("mail.username", settings.String(nil, "mail.username"))
	config.Add("mail.password", settings.String(nil, "mail.password"))
	config.Add("mail.from.address", settings.String(nil, "mail.from_address"))
	config.Add("mail.from.name", settings.String(nil, "mail.from_name"))
}
