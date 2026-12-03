package jobs

import (
	"fmt"
	"time"

	contractsconfig "github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/facades"
	goravelmail "github.com/goravel/framework/mail"
)

// SendMailMaxAttempts is how often a mail is tried before it lands in failed_jobs.
const SendMailMaxAttempts = 5

// sendMailBackoff is the wait before retry n (attempt 1 failed → backoff[0], …).
var sendMailBackoff = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second, 20 * time.Second}

// SendMail delivers one already-rendered mail. MailService.Send renders the
// template at request time (template errors fail fast) and queues this job;
// SMTP errors are retried with backoff by the queue worker.
//
// Args: to, subject, html body.
type SendMail struct {
}

func (r *SendMail) Signature() string {
	return "send_mail"
}

func (r *SendMail) Handle(args ...any) error {
	if len(args) != 3 {
		return fmt.Errorf("send_mail: expected 3 arguments, got %d", len(args))
	}

	to, ok1 := args[0].(string)
	subject, ok2 := args[1].(string)
	body, ok3 := args[2].(string)
	if !ok1 || !ok2 || !ok3 {
		return fmt.Errorf("send_mail: arguments must be strings")
	}

	return Deliver(to, subject, body)
}

// ShouldRetry retries SMTP failures with backoff (queue.JobWithShouldRetry).
func (r *SendMail) ShouldRetry(err error, attempt int) (bool, time.Duration) {
	if attempt >= SendMailMaxAttempts {
		return false, 0
	}

	return true, sendMailBackoff[min(attempt, len(sendMailBackoff))-1]
}

// SMTP is the connection and sender a mail goes out with.
type SMTP struct {
	Host        string
	Port        int
	Username    string
	Password    string
	FromAddress string
	FromName    string
}

// SMTPSettings returns the effective SMTP settings for each send (set by the
// services package: Settings › System › Mail, else MAIL_*), so a change
// saved in the admin panel applies to the next mail without a restart.
var SMTPSettings func() SMTP

// Deliver hands a rendered HTML mail to the configured driver ("dev" stores
// it as a file under storage/mail, "smtp" delivers it over SMTP).
func Deliver(to, subject, html string) error {
	if facades.Config().GetString("mail.driver") == "dev" {
		path, err := StoreDevMail(devMailDir, to, subject, html)
		if err != nil {
			return err
		}
		facades.Log().Info("dev mail stored: " + path)

		return nil
	}

	config := facades.Config()
	settings := SMTP{
		Host: config.GetString("mail.host"), Port: config.GetInt("mail.port"),
		Username: config.GetString("mail.username"), Password: config.GetString("mail.password"),
		FromAddress: config.GetString("mail.from.address"), FromName: config.GetString("mail.from.name"),
	}
	if SMTPSettings != nil {
		settings = SMTPSettings()
	}

	// The settings go in through an overlay, never config.Add: the config
	// store (viper) is not safe for writes while requests read it.
	return goravelmail.SendMail(smtpConfig{Config: config, smtp: settings}, goravelmail.Params{
		To: []string{to}, Subject: subject, HTML: html,
		FromAddress: settings.FromAddress, FromName: settings.FromName,
	})
}

// smtpConfig answers the mail.* keys SendMail reads from one SMTP value.
type smtpConfig struct {
	contractsconfig.Config
	smtp SMTP
}

func (c smtpConfig) GetString(path string, defaultValue ...string) string {
	switch path {
	case "mail.host":
		return c.smtp.Host
	case "mail.username":
		return c.smtp.Username
	case "mail.password":
		return c.smtp.Password
	case "mail.from.address":
		return c.smtp.FromAddress
	case "mail.from.name":
		return c.smtp.FromName
	}

	return c.Config.GetString(path, defaultValue...)
}

func (c smtpConfig) GetInt(path string, defaultValue ...int) int {
	if path == "mail.port" {
		return c.smtp.Port
	}

	return c.Config.GetInt(path, defaultValue...)
}
