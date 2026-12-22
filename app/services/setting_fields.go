package services

import (
	"goravel/app/jobs"
	"goravel/app/support"
)

// System settings without a feature switch, shown as cards on Settings ›
// System. A value saved in the panel wins; a field's environment variable
// is only the fallback until then (older .env deployments keep working).

// MailSettings is the SMTP connection (read on every send, so a change
// needs no restart; see MailSMTP).
var MailSettings = []SettingField{
	{Key: "mail.host", Kind: KindString, Default: "127.0.0.1"},
	{Key: "mail.port", Kind: KindInt, Default: "1025", Min: 1, Max: 65535}, // local SMTP catcher
	{Key: "mail.username", Kind: KindString},
	{Key: "mail.password", Kind: KindSecret},
	{Key: "mail.from_address", Kind: KindString, Default: "noreply@saas.test", Email: true},
	{Key: "mail.from_name", Kind: KindString, Default: "Goravel Dashboard"},
}

// TeamSettings: how many teams one member may start, and how many others
// they may join by invitation (teams they own do not count as joined).
var TeamSettings = []SettingField{
	{Key: "limits.teams_per_user", Kind: KindInt, Default: "1", Min: 1, Max: 100},
	{Key: "limits.teams_joined_per_user", Kind: KindInt, Default: "10", Min: 1, Max: 100},
}

// RetentionSettings drive app:prune (read notifications are pruned by the
// Notifications feature's own setting).
var RetentionSettings = []SettingField{
	// Expired links serve no purpose once past their lifetime.
	{Key: "prune.token_grace_hours", Kind: KindInt, Default: "1", Min: 0, Max: 720},
	{Key: "prune.failed_jobs_days", Kind: KindInt, Default: "30", Min: 0, Max: 3650},
	{Key: "prune.activity_logs_days", Kind: KindInt, Default: "365", Min: 0, Max: 3650},
	{Key: "prune.payment_events_days", Kind: KindInt, Default: "365", Min: 0, Max: 3650},
	{Key: "prune.mail_logs_days", Kind: KindInt, Default: "30", Min: 0, Max: 3650},
}

func init() {
	jobs.SMTPSettings = MailSMTP
	support.DisplayTimezoneSetting = func() string {
		return NewSettingsService().String(nil, "app.display_timezone")
	}
	support.TimezoneLockedSetting = func() bool {
		return NewSettingsService().Bool(nil, "app.lock_timezone")
	}
}

// MailSMTP is the effective SMTP connection: a change saved in the admin
// panel applies to the next mail, in the web process and the queue worker
// alike (settings are cached for settings.cache_ttl).
func MailSMTP() jobs.SMTP {
	settings := NewSettingsService()

	return jobs.SMTP{
		Host:        settings.String(nil, "mail.host"),
		Port:        settings.Int(nil, "mail.port"),
		Username:    settings.String(nil, "mail.username"),
		Password:    settings.String(nil, "mail.password"),
		FromAddress: settings.String(nil, "mail.from_address"),
		FromName:    settings.String(nil, "mail.from_name"),
	}
}
