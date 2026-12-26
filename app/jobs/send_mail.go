package jobs

import (
	"errors"
	"fmt"
	"time"

	"github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/facades"
	"github.com/spf13/cast"
)

// SendMailMaxAttempts is how often a mail is tried before it lands in failed_jobs.
const SendMailMaxAttempts = 5

// sendMailBackoff is the wait before retry n (attempt 1 failed → backoff[0], …).
var sendMailBackoff = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second, 20 * time.Second}

// SendMail delivers one already-rendered mail. MailService.Send renders the
// template at request time (template errors fail fast) and queues this job;
// SMTP errors are retried with backoff by the queue worker.
//
// Args: to, subject, html body, and the mail's log row (0: none; mails
// queued before the mail log carry only the first three).
type SendMail struct {
}

func (r *SendMail) Signature() string {
	return "send_mail"
}

func (r *SendMail) Handle(args ...any) error {
	if len(args) != 3 && len(args) != 4 {
		return fmt.Errorf("send_mail: expected 3 or 4 arguments, got %d", len(args))
	}
	var logID uint
	if len(args) == 4 {
		logID = cast.ToUint(args[3])
	}

	to, ok1 := args[0].(string)
	subject, ok2 := args[1].(string)
	body, ok3 := args[2].(string)
	if !ok1 || !ok2 || !ok3 {
		return fmt.Errorf("send_mail: arguments must be strings")
	}

	// Checked again at delivery: an address can be suppressed after the
	// mail was queued, and a retry would only bounce again.
	if IsSuppressed != nil && IsSuppressed(to) {
		facades.Log().Info("mail not sent: " + to + " is suppressed")
		delivered(logID, nil, true)
		return nil
	}
	err := Deliver(to, subject, body)
	delivered(logID, err, false)
	// A mailbox that does not exist will not exist on the next try either:
	// the job ends here (Deliver suppressed the address).
	var rejected *RecipientRejectedError
	if errors.As(err, &rejected) {
		facades.Log().Warning(rejected.Error() + "; the address is suppressed")
		return nil
	}

	return err
}

// The worker finds ShouldRetry by a type assertion: a signature that no
// longer matches would drop the backoff without a compile error.
var _ queue.JobWithShouldRetry = (*SendMail)(nil)

// ShouldRetry retries SMTP failures with backoff; the job's own limit
// replaces the worker's tries.
func (r *SendMail) ShouldRetry(err error, attempt, _ int) (bool, time.Duration) {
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

// OnRecipientRejected records an address the mail server refused for good
// (set by the services package: the mail suppression list).
var OnRecipientRejected func(to, reason string)

// OnDelivered records how a delivery attempt of a logged mail ended (set by
// the services package: the mail log).
var OnDelivered func(logID uint, err error, suppressed bool)

func delivered(logID uint, err error, suppressed bool) {
	if OnDelivered != nil {
		OnDelivered(logID, err, suppressed)
	}
}

// IsSuppressed reports an address no queued mail may go to (set by the
// services package). The panel's test mail calls Deliver and skips it.
var IsSuppressed func(to string) bool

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

	err := sendSMTP(settings, to, subject, html)
	var rejected *RecipientRejectedError
	if errors.As(err, &rejected) && OnRecipientRejected != nil {
		OnRecipientRejected(rejected.To, rejected.Reason)
	}

	return err
}
