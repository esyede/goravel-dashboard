package services

import (
	"errors"
	"fmt"
	"strings"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/jobs"
	"goravel/app/models"
)

// The mail log: a row per mail the app sends, written when the mail is
// queued and moved on as each delivery attempt ends. Logging never stops a
// mail: its own errors are only logged.
const (
	MailStatusQueued     = "queued"
	MailStatusSent       = "sent"
	MailStatusFailed     = "failed" // the last attempt failed; the queue may try again
	MailStatusSuppressed = "suppressed"
	MailStatusRefused    = "refused" // the mail server refused the address for good
)

var MailStatuses = []string{MailStatusQueued, MailStatusSent, MailStatusFailed, MailStatusSuppressed, MailStatusRefused}

const mailErrorMax = 500

func init() {
	jobs.OnDelivered = RecordDelivery
}

// OpenMailLog starts a mail's row; 0 when it could not be written.
func OpenMailLog(template, recipient, subject, status string) uint {
	row := models.MailLog{Template: template, Recipient: strings.ToLower(recipient), Subject: clip(subject, 255), Status: status}
	if err := facades.Orm().Query().Create(&row); err != nil {
		facades.Log().Error(fmt.Sprintf("mail log %s: %v", template, err))
		return 0
	}

	return row.ID
}

// FailMailLog marks a mail failed that never reached a worker (the queue
// refused it). Only a row still queued: a job run in place has recorded
// its own outcome.
func FailMailLog(id uint, err error) {
	if id == 0 || err == nil {
		return
	}
	if _, updateErr := facades.Orm().Query().Model(&models.MailLog{}).Where("id", id).Where("status", MailStatusQueued).
		Update(map[string]any{"status": MailStatusFailed, "error": clip(err.Error(), mailErrorMax)}); updateErr != nil {
		facades.Log().Error(fmt.Sprintf("mail log %d: %v", id, updateErr))
	}
}

// RecordDelivery records how a delivery attempt of a logged mail ended:
// err is Deliver's answer, suppressed a mail not sent to a suppressed
// address.
func RecordDelivery(id uint, err error, suppressed bool) {
	if id == 0 {
		return
	}
	values := map[string]any{}
	var rejected *jobs.RecipientRejectedError
	switch {
	case suppressed:
		values["status"] = MailStatusSuppressed
	case err == nil:
		values["status"], values["error"], values["sent_at"] = MailStatusSent, nil, carbon.NewDateTime(carbon.Now())
	case errors.As(err, &rejected):
		values["status"], values["error"] = MailStatusRefused, clip(err.Error(), mailErrorMax)
	default:
		values["status"], values["error"] = MailStatusFailed, clip(err.Error(), mailErrorMax)
	}
	query := facades.Orm().Query().Model(&models.MailLog{}).Where("id", id)
	if _, err := query.Update(values); err != nil {
		facades.Log().Error(fmt.Sprintf("mail log %d: %v", id, err))
		return
	}
	if _, err := facades.Orm().Query().Exec("UPDATE mail_logs SET attempts = attempts + 1 WHERE id = ?", id); err != nil {
		facades.Log().Error(fmt.Sprintf("mail log %d: %v", id, err))
	}
}
