package services

import (
	"errors"
	"fmt"
	"html"
	"html/template"
	"io/fs"
	"regexp"
	"strings"

	"github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/facades"

	"goravel/app/jobs"
	"goravel/app/support"
)

// ErrTemplateMissing is returned when no template file exists for a
// key/locale (fail loudly).
var ErrTemplateMissing = errors.New("mail.template_missing")

// TemplateKeys lists every mail template key (D16).
var TemplateKeys = []string{"auth.magic_link", "auth.signup", "auth.email_change", "auth.email_changed", "admin.magic_link", "invite.member", "account.deleted", "auth.new_device", "billing.reminder", "billing.paid", "mail.test", "admin.alert_failed_jobs", "admin.alert_queue_stuck", "admin.alert_payments_refused", "apps.reminder"}

// templatePlaceholders whitelists the {{placeholders}} allowed per key (I18).
var templatePlaceholders = map[string][]string{
	"auth.magic_link":              {"app", "link", "minutes"},
	"auth.signup":                  {"app", "link", "minutes"},
	"auth.email_change":            {"app", "link", "minutes"},
	"auth.email_changed":           {"app", "email"},
	"admin.magic_link":             {"app", "link", "minutes"},
	"invite.member":                {"app", "team", "email", "link"},
	"account.deleted":              {"app"},
	"auth.new_device":              {"app", "device", "ip", "time", "link"},
	"billing.reminder":             {"app", "team", "plan", "days", "date", "amount", "link"},
	"billing.paid":                 {"app", "team", "plan", "number", "amount", "date", "link"},
	"mail.test":                    {"app"},
	"admin.alert_failed_jobs":      {"app", "count", "link"},
	"admin.alert_queue_stuck":      {"app", "count", "link"},
	"admin.alert_payments_refused": {"app", "count", "link"},
	"apps.reminder":                {"app", "team", "title", "note", "link"},
}

var placeholderPattern = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_]+)\s*\}\}`)

type MailService struct {
}

func NewMailService() *MailService {
	return &MailService{}
}

// Placeholders returns the whitelist for one template key (I18).
func Placeholders(key string) []string {
	return templatePlaceholders[key]
}

// Send renders the template key in the recipient locale and queues delivery
// (D16, I18). Template errors are returned right away; SMTP failures are
// retried by the queue worker (jobs.SendMail) and end up in failed_jobs.
// Unknown placeholders become empty and are logged; data["app"] defaults to
// the runtime app name (M9-1).
func (r *MailService) Send(key, locale, to string, data map[string]string) error {
	// The mail server refused this address for good: sending again only
	// bounces (MailSuppressionService).
	subject, htmlBody, err := r.compose(key, locale, data)
	if err != nil {
		return err
	}
	if NewMailSuppressionService().Suppressed(to) {
		facades.Log().Info(fmt.Sprintf("mail %s not sent: %s is suppressed", key, to))
		OpenMailLog(key, to, subject, MailStatusSuppressed)
		return nil
	}

	logID := OpenMailLog(key, to, subject, MailStatusQueued)
	err = facades.Queue().Job(&jobs.SendMail{}, []queue.Arg{
		{Type: "string", Value: to},
		{Type: "string", Value: subject},
		{Type: "string", Value: htmlBody},
		{Type: "uint", Value: logID},
	}).OnConnection(facades.Config().GetString("queue.default", "sync")).Dispatch()
	FailMailLog(logID, err)

	return err
}

// SendNow renders and delivers immediately, bypassing the queue (mail:preview).
func (r *MailService) SendNow(key, locale, to string, data map[string]string) error {
	subject, htmlBody, err := r.compose(key, locale, data)
	if err != nil {
		return err
	}

	logID := OpenMailLog(key, to, subject, MailStatusQueued)
	err = jobs.Deliver(to, subject, htmlBody)
	RecordDelivery(logID, err, false)

	return err
}

// compose renders the subject and the layout-wrapped HTML body.
func (r *MailService) compose(key, locale string, data map[string]string) (string, string, error) {
	subject, body, err := r.Render(key, locale, data)
	if err != nil {
		return "", "", err
	}

	htmlBody, err := renderLayout(subject, body)
	if err != nil {
		return "", "", err
	}

	return subject, htmlBody, nil
}

// Render loads the file template (locale → en fallback) and replaces
// whitelisted placeholders with escaped values.
func (r *MailService) Render(key, locale string, data map[string]string) (string, string, error) {
	if locale == "" {
		locale = "en"
	}
	// Locked to one language: every mail in it, whatever the recipient chose.
	if locked, ok := LockedLocale(nil); ok {
		locale = locked
	}

	subject, body, err := resolveTemplate(key, locale)
	if err != nil {
		return "", "", err
	}

	if data == nil {
		data = map[string]string{}
	}
	if _, ok := data["app"]; !ok {
		data["app"] = NewSettingsService().String(nil, "app.name")
	}

	return fill(key, subject, data, false), fill(key, body, data, true), nil
}

// ReadTemplateFile loads one file default: first line "Subject: …", rest body HTML.
func ReadTemplateFile(key, locale string) (string, string, error) {
	name := "resources/views/mail/templates/" + key + "." + locale + ".tmpl"

	raw, err := fs.ReadFile(support.Assets, name)
	if err != nil {
		return "", "", fmt.Errorf("mail template %s.%s: %w", key, locale, ErrTemplateMissing)
	}

	subject, body, ok := strings.Cut(string(raw), "\n")
	if !ok || !strings.HasPrefix(subject, "Subject: ") {
		return "", "", fmt.Errorf("mail template %s.%s: malformed file: %w", key, locale, ErrTemplateMissing)
	}

	return strings.TrimPrefix(subject, "Subject: "), strings.TrimSpace(body), nil
}

// resolveTemplate reads the file template for locale, falling back to en.
func resolveTemplate(key, locale string) (string, string, error) {
	for _, loc := range []string{locale, "en"} {
		if subject, body, err := ReadTemplateFile(key, loc); err == nil {
			return subject, body, nil
		}
	}

	return "", "", fmt.Errorf("mail template %s.%s: %w", key, locale, ErrTemplateMissing)
}

// fill replaces {{placeholders}} with data values; unknown placeholders become
// empty and are logged (I18). Body values are HTML-escaped, subject values raw.
func fill(key, text string, data map[string]string, escape bool) string {
	return placeholderPattern.ReplaceAllStringFunc(text, func(match string) string {
		name := placeholderPattern.FindStringSubmatch(match)[1]

		allowed := false
		for _, whitelist := range templatePlaceholders[key] {
			if whitelist == name {
				allowed = true
				break
			}
		}
		if !allowed {
			facades.Log().Warning(fmt.Sprintf("mail template %s: unknown placeholder %q", key, name))
			return ""
		}

		value := data[name]
		if escape {
			return html.EscapeString(value)
		}

		return value
	})
}

// renderLayout wraps rendered body HTML in the shared mail layout.
func renderLayout(subject, body string) (string, error) {
	raw, err := fs.ReadFile(support.Assets, "resources/views/mail/layout.tmpl")
	if err != nil {
		return "", err
	}

	tmpl, err := template.New("layout.tmpl").Parse(string(raw))
	if err != nil {
		return "", err
	}

	var out strings.Builder
	if err := tmpl.Execute(&out, map[string]any{
		"subject": subject,
		"appName": NewSettingsService().String(nil, "app.name"),
		"title":   "",
		"content": template.HTML(body),
		"footer":  "",
	}); err != nil {
		return "", err
	}

	return out.String(), nil
}
