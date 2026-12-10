package services

import (
	"errors"
	"fmt"

	"github.com/goravel/framework/facades"

	"goravel/app/jobs"
	"goravel/app/models"
	"goravel/app/support"
)

func init() {
	jobs.OnRecipientRejected = func(to, reason string) {
		if err := NewMailSuppressionService().Add(to, reason); err != nil {
			facades.Log().Error(fmt.Sprintf("mail suppression: %v", err))
		}
	}
	jobs.IsSuppressed = NewMailSuppressionService().Suppressed
}

// MailSuppressionService keeps the addresses no mail goes to: the mail
// server refused them for good (jobs.RecipientRejectedError). Sending to
// them again would only bounce and wear down the sender's reputation. An
// admin removes an entry on Settings › System › Suppressed addresses once
// the mailbox works again.
type MailSuppressionService struct {
}

func NewMailSuppressionService() *MailSuppressionService {
	return &MailSuppressionService{}
}

// Suppressed reports whether no mail may go to email.
func (r *MailSuppressionService) Suppressed(email string) bool {
	count, err := facades.Orm().Query().Model(&models.MailSuppression{}).Where("email", NormalizeEmail(email)).Count()
	if err != nil {
		facades.Log().Error(fmt.Sprintf("mail suppression lookup: %v", err))
		return false
	}

	return count > 0
}

// Add suppresses email (again: an address already listed keeps its entry).
func (r *MailSuppressionService) Add(email, reason string) error {
	email = NormalizeEmail(email)
	if r.Suppressed(email) {
		return nil
	}
	row := models.MailSuppression{Email: email, Reason: support.Truncate(reason, 255)}
	if err := facades.Orm().Query().Create(&row); err != nil {
		// Two refusals of one address at once: the other insert won.
		if r.Suppressed(email) {
			return nil
		}
		return fmt.Errorf("suppress %s: %w", email, err)
	}

	return nil
}

// ErrSuppressionNotFound: no entry with that id.
var ErrSuppressionNotFound = errors.New("admin.suppressions.not_found")

// Remove lets mail go to an address again; it returns the address.
func (r *MailSuppressionService) Remove(id uint) (string, error) {
	var row models.MailSuppression
	if err := facades.Orm().Query().Where("id", id).First(&row); err != nil {
		return "", err
	}
	if row.ID == 0 {
		return "", ErrSuppressionNotFound
	}
	if _, err := facades.Orm().Query().Where("id", id).Delete(&models.MailSuppression{}); err != nil {
		return "", err
	}

	return row.Email, nil
}
