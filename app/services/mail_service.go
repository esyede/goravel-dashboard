package services

import (
	"errors"
	"fmt"
	"html"
	"html/template"
	"io/fs"
	"regexp"
	"strings"

	"github.com/goravel/framework/contracts/mail"
	"github.com/goravel/framework/facades"

	"goravel/app/support"
)

// ErrTemplateMissing is returned when no template file exists for a
// key/locale (fail loudly).
var ErrTemplateMissing = errors.New("mail.template_missing")

// TemplateKeys lists every mail template key (D16).
var TemplateKeys = []string{"auth.magic_link", "auth.email_change", "admin.magic_link", "invite.member", "account.deleted"}

// templatePlaceholders whitelists the {{placeholders}} allowed per key (I18).
var templatePlaceholders = map[string][]string{
	"auth.magic_link":   {"app", "link"},
	"auth.email_change": {"app", "link"},
	"admin.magic_link":  {"app", "link"},
	"invite.member":     {"app", "team", "email", "link"},
	"account.deleted":   {"app"},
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

// Send renders the template key in the recipient locale and mails it (D16, I18).
// Unknown placeholders become empty and are logged; data["app"] defaults to the
// runtime app name (M9-1).
func (r *MailService) Send(key, locale, to string, data map[string]string) error {
	subject, body, err := r.Render(key, locale, data)
	if err != nil {
		return err
	}

	htmlBody, err := renderLayout(subject, body)
	if err != nil {
		return err
	}

	return facades.Mail().
		To([]string{to}).
		Subject(subject).
		Content(mail.Content{
			Html: htmlBody,
		}).
		Send()
}

// Render loads the file template (locale → en fallback) and replaces
// whitelisted placeholders with escaped values.
func (r *MailService) Render(key, locale string, data map[string]string) (string, string, error) {
	if locale == "" {
		locale = "en"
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
