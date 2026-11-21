package unit

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goravel/framework/support"
	"github.com/stretchr/testify/suite"

	"goravel/app/services"
)

// fixtureLocale is a locale no real template ships with, so fixtures written
// for it never shadow the real files (and fall back to en when absent).
const fixtureLocale = "zz"

type MailServiceTestSuite struct {
	suite.Suite
	mail     *services.MailService
	fixtures []string
}

func TestMailServiceTestSuite(t *testing.T) {
	suite.Run(t, new(MailServiceTestSuite))
}

func (s *MailServiceTestSuite) SetupTest() {
	s.mail = services.NewMailService()
}

func (s *MailServiceTestSuite) TearDownTest() {
	for _, path := range s.fixtures {
		_ = os.Remove(path)
	}
	s.fixtures = nil
}

// fixture writes a throwaway template file for key in fixtureLocale.
func (s *MailServiceTestSuite) fixture(key, subject, body string) {
	path := filepath.Join(support.RelativePath, "resources", "views", "mail", "templates", key+"."+fixtureLocale+".tmpl")
	s.Nil(os.WriteFile(path, []byte("Subject: "+subject+"\n"+body+"\n"), 0o644))
	s.fixtures = append(s.fixtures, path)
}

// The locale's own file wins over the en fallback.
func (s *MailServiceTestSuite) TestLocaleFileWins() {
	s.fixture("auth.magic_link", "ZZ {{app}}", "<p>zz body {{link}}</p>")

	subject, body, err := s.mail.Render("auth.magic_link", fixtureLocale, map[string]string{"app": "App", "link": "https://x.test/l"})
	s.Nil(err)
	s.Equal("ZZ App", subject)
	s.Equal(`<p>zz body https://x.test/l</p>`, body)
}

// Acceptance: the shipped file templates render, with en as the fallback.
func (s *MailServiceTestSuite) TestFallsBackToFile() {
	subject, body, err := s.mail.Render("auth.magic_link", "en", map[string]string{"app": "App", "link": "https://x.test/l"})
	s.Nil(err)
	s.Contains(subject, "Your login link for App")
	s.Contains(body, "https://x.test/l")
	s.Contains(body, "Log in to App")

	// Unknown locale falls back to the en file default.
	subject, _, err = s.mail.Render("invite.member", "fr", map[string]string{"app": "App", "team": "Acme", "email": "a@b.test", "link": "https://x.test/l"})
	s.Nil(err)
	s.Contains(subject, "invited you to join")
}

// Acceptance: unknown placeholders become empty and are logged (I18).
func (s *MailServiceTestSuite) TestUnknownPlaceholderEmptyAndLogged() {
	s.fixture("auth.magic_link", "S {{evil}}", "<p>x {{link}} {{evil}}</p>")

	_, body, err := s.mail.Render("auth.magic_link", fixtureLocale, map[string]string{"link": "https://x.test/l"})
	s.Nil(err)
	s.Equal(`<p>x https://x.test/l </p>`, body)

	logged := false
	matches, _ := filepath.Glob(filepath.Join(support.RelativePath, "storage", "logs", "*.log"))
	for _, path := range matches {
		raw, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(raw), `unknown placeholder "evil"`) {
			logged = true
		}
	}
	s.True(logged, "unknown placeholder warning not logged")
}

// Acceptance: a missing key errors loudly.
func (s *MailServiceTestSuite) TestMissingKeyErrorsLoudly() {
	_, _, err := s.mail.Render("nope.nope", "en", nil)
	s.True(errors.Is(err, services.ErrTemplateMissing))

	err = s.mail.Send("nope.nope", "en", "a@b.test", nil)
	s.True(errors.Is(err, services.ErrTemplateMissing))
}

// Whitelisted placeholders missing from data resolve to empty, not literal text.
func (s *MailServiceTestSuite) TestMissingDataResolvesEmpty() {
	s.fixture("invite.member", "T {{team}}", "<p>{{email}}|{{team}}</p>")

	subject, body, err := s.mail.Render("invite.member", fixtureLocale, map[string]string{"team": "Acme"})
	s.Nil(err)
	s.Equal("T Acme", subject)
	s.Equal("<p>|Acme</p>", body)
}

// Body values are HTML-escaped so arbitrary team names cannot inject markup.
func (s *MailServiceTestSuite) TestBodyValuesEscaped() {
	s.fixture("invite.member", "T {{team}}", "<p>{{team}}</p>")

	_, body, err := s.mail.Render("invite.member", fixtureLocale, map[string]string{"team": "<b>x</b>"})
	s.Nil(err)
	s.Equal("<p>&lt;b&gt;x&lt;/b&gt;</p>", body)
}

// Acceptance M10-2: every template key renders fully in both locales with no
// literal placeholder left behind.
func (s *MailServiceTestSuite) TestEveryTemplateRendersInBothLocales() {
	data := map[string]string{
		"app":   "App",
		"link":  "https://x.test/l",
		"team":  "Acme",
		"email": "a@b.test",
	}

	for _, key := range services.TemplateKeys {
		for _, locale := range []string{"en", "id"} {
			subject, body, err := s.mail.Render(key, locale, data)
			s.Nil(err, key+"."+locale)
			s.NotEmpty(subject, key+"."+locale)
			s.NotEmpty(body, key+"."+locale)
			s.NotContains(subject, "{{", key+"."+locale)
			s.NotContains(body, "{{", key+"."+locale)
			for _, placeholder := range services.Placeholders(key) {
				if placeholder == "link" {
					s.Contains(body, data[placeholder], key+"."+locale)
				}
			}
		}
	}
}
