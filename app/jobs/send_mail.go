package jobs

import (
	"fmt"
	"time"

	"github.com/goravel/framework/contracts/mail"
	"github.com/goravel/framework/facades"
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

// BeforeDeliver refreshes the SMTP configuration before each send (set by
// the services package: Settings › System › Mail, environment wins).
var BeforeDeliver func()

// Deliver hands a rendered HTML mail to the configured driver ("dev" stores
// it as a file under storage/mail, "smtp" delivers it over SMTP).
func Deliver(to, subject, html string) error {
	if BeforeDeliver != nil {
		BeforeDeliver()
	}

	if facades.Config().GetString("mail.driver") == "dev" {
		path, err := StoreDevMail(devMailDir, to, subject, html)
		if err != nil {
			return err
		}
		facades.Log().Info("dev mail stored: " + path)

		return nil
	}

	return facades.Mail().
		To([]string{to}).
		Subject(subject).
		Content(mail.Content{Html: html}).
		Send()
}
