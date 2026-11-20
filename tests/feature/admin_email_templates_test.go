package feature

import (
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/tests"
)

type AdminEmailTemplatesTestSuite struct {
	suite.Suite
	tests.TestCase
	auth *services.AdminAuthService
	mail *services.MailService
}

func TestAdminEmailTemplatesTestSuite(t *testing.T) {
	suite.Run(t, new(AdminEmailTemplatesTestSuite))
}

func (s *AdminEmailTemplatesTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.auth = services.NewAdminAuthService()
	s.mail = services.NewMailService()

	// TruncateAllTables wipes the migration seeds; recreate the file-default rows.
	for _, key := range services.TemplateKeys {
		for _, locale := range []string{"en", "id"} {
			subject, body, err := services.ReadTemplateFile(key, locale)
			s.Nil(err)
			s.Nil(facades.Orm().Query().Create(&models.EmailTemplate{
				Key: key, Locale: locale, Subject: subject, BodyHTML: body,
			}))
		}
	}
}

func (s *AdminEmailTemplatesTestSuite) TestIndexAndShowRender() {
	cookie := s.login()
	row := s.template()

	body := s.content(s.get(cookie, "/admin/email-templates"))
	s.Contains(body, `"templates":`)
	s.Contains(body, `"auth.magic_link"`)

	show := s.content(s.get(cookie, "/admin/email-templates/"+tid(row.ID)))
	s.Contains(show, `"placeholders":["app","link"]`)
	s.Contains(show, "{{link}}")
	s.Contains(show, "<!DOCTYPE html>") // preview renders the real layout
}

func (s *AdminEmailTemplatesTestSuite) TestEditMarksCustomized() {
	cookie := s.login()
	row := s.template()

	form := url.Values{"subject": {"My subject"}, "body_html": {"<p>hello {{link}}</p>"}}.Encode()
	res := s.patchForm(cookie, "/admin/email-templates/"+tid(row.ID), form)
	res.AssertFound()
	s.Equal("/admin/email-templates/"+tid(row.ID), res.Headers().Get("Location"))

	var fresh models.EmailTemplate
	s.Nil(facades.Orm().Query().Where("id", row.ID).FirstOrFail(&fresh))
	s.Equal("My subject", fresh.Subject)
	s.True(fresh.IsCustomized)

	// The edited copy now wins over the file default (I18).
	subject, _, err := s.mail.Effective(row.Key, row.Locale)
	s.Nil(err)
	s.Equal("My subject", subject)

	s.Contains(s.content(s.get(cookie, "/admin/email-templates/"+tid(row.ID))), `"admin.emailTemplates.updated"`)

	// Template edits are audited (M8-1).
	var log models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "admin.email_template_updated").Where("subject_id", row.ID).FirstOrFail(&log))
	s.Equal("admin", log.ActorType)
}

func (s *AdminEmailTemplatesTestSuite) TestResetRestoresFileDefault() {
	cookie := s.login()
	row := s.template()

	s.patchForm(cookie, "/admin/email-templates/"+tid(row.ID),
		url.Values{"subject": {"Changed"}, "body_html": {"<p>changed</p>"}}.Encode())

	res := s.postForm(cookie, "/admin/email-templates/"+tid(row.ID)+"/reset", "")
	res.AssertFound()

	var fresh models.EmailTemplate
	s.Nil(facades.Orm().Query().Where("id", row.ID).FirstOrFail(&fresh))
	s.False(fresh.IsCustomized)

	fileSubject, fileBody, err := services.ReadTemplateFile(row.Key, row.Locale)
	s.Nil(err)
	s.Equal(fileSubject, fresh.Subject)
	s.Equal(fileBody, fresh.BodyHTML)

	s.Contains(s.content(s.get(cookie, "/admin/email-templates/"+tid(row.ID))), `"admin.emailTemplates.reset_done"`)

	var log models.ActivityLog
	s.Nil(facades.Orm().Query().Where("action", "admin.email_template_reset").Where("subject_id", row.ID).FirstOrFail(&log))
}

// Acceptance M10-3: edit → send test mail to app.support_email → received with changes.
func (s *AdminEmailTemplatesTestSuite) TestSendTestMail() {
	s.requireSMTP()

	cookie := s.login()
	row := s.template()

	// No support email yet → refused with a lang message.
	s.postForm(cookie, "/admin/email-templates/"+tid(row.ID)+"/test", "").AssertFound()
	s.Contains(s.content(s.get(cookie, "/admin/email-templates/"+tid(row.ID))), `"admin.emailTemplates.test_no_recipient"`)

	s.Empty(services.NewSettingsService().Update(map[string]string{"app.support_email": "support@saas.test"}))

	s.patchForm(cookie, "/admin/email-templates/"+tid(row.ID),
		url.Values{"subject": {"Edited subject"}, "body_html": {"<p>edited body</p>"}}.Encode())

	s.postForm(cookie, "/admin/email-templates/"+tid(row.ID)+"/test", "").AssertFound()
	s.Contains(s.content(s.get(cookie, "/admin/email-templates/"+tid(row.ID))), `"admin.emailTemplates.test_sent"`)
}

func (s *AdminEmailTemplatesTestSuite) TestValidation() {
	cookie := s.login()
	row := s.template()

	s.patchForm(cookie, "/admin/email-templates/"+tid(row.ID),
		url.Values{"subject": {""}, "body_html": {""}}.Encode())

	body := s.content(s.get(cookie, "/admin/email-templates/"+tid(row.ID)))
	s.Contains(body, `"admin.emailTemplates.errors.subject_required"`)
	s.Contains(body, `"admin.emailTemplates.errors.body_required"`)
}

func (s *AdminEmailTemplatesTestSuite) TestUnknownTemplate404() {
	cookie := s.login()

	s.get(cookie, "/admin/email-templates/999999").AssertStatus(http.StatusNotFound)
}

// requireSMTP skips mail-delivery asserts when the test mail catcher is down.
func (s *AdminEmailTemplatesTestSuite) requireSMTP() {
	address := net.JoinHostPort(
		facades.Config().GetString("mail.host"),
		strconv.Itoa(facades.Config().GetInt("mail.port")),
	)

	conn, err := net.DialTimeout("tcp", address, 500*time.Millisecond)
	if err != nil {
		s.T().Skip("SMTP catcher unreachable at " + address)
	}
	_ = conn.Close()
}

func (s *AdminEmailTemplatesTestSuite) template() *models.EmailTemplate {
	var row models.EmailTemplate
	s.Nil(facades.Orm().Query().Where("key", "auth.magic_link").Where("locale", "en").FirstOrFail(&row))

	return &row
}

func tid(value uint) string {
	return strconv.FormatUint(uint64(value), 10)
}

func (s *AdminEmailTemplatesTestSuite) login() *http.Cookie {
	s.Nil(facades.Orm().Query().Create(&models.Admin{Name: "Root", Email: "admin@saas.test", Locale: "en"}))

	raw, err := s.auth.RequestMagicLink("admin@saas.test")
	s.Nil(err)

	res, err := s.Http(s.T()).Get("/admin/login/magic/" + raw)
	s.Nil(err)
	res.AssertFound()

	for _, cookie := range res.Cookies() {
		if cookie.Name == facades.Config().GetString("session.cookie") {
			return cookie
		}
	}

	s.FailNow("session cookie missing")

	return nil
}

func (s *AdminEmailTemplatesTestSuite) get(cookie *http.Cookie, uri string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).Get(uri)
	s.Nil(err)

	return res
}

func (s *AdminEmailTemplatesTestSuite) postForm(cookie *http.Cookie, uri, form string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Post(uri, strings.NewReader(form))
	s.Nil(err)

	return res
}

func (s *AdminEmailTemplatesTestSuite) patchForm(cookie *http.Cookie, uri, form string) testinghttp.Response {
	res, err := s.Http(s.T()).WithCookie(cookie).
		WithHeader("Content-Type", "application/x-www-form-urlencoded").
		Patch(uri, strings.NewReader(form))
	s.Nil(err)

	return res
}

func (s *AdminEmailTemplatesTestSuite) content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	// Inertia escapes forward slashes in its JSON payload.
	return strings.ReplaceAll(body, `\/`, "/")
}
