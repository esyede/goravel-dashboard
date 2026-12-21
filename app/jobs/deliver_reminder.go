package jobs

import (
	"fmt"

	"github.com/spf13/cast"
)

// DeliverReminderHandler sends one recipient's copy of a reminder
// (services/reminders.go sets it: this package cannot import services).
var DeliverReminderHandler func(reminderID, userID uint) error

// DeliverReminder is one recipient's copy of a reminder, in the app and by
// email. One job per recipient, so a retry never repeats the others.
//
// Args: the reminder id and the user id.
type DeliverReminder struct{}

func (r *DeliverReminder) Signature() string {
	return "apps_deliver_reminder"
}

func (r *DeliverReminder) Handle(args ...any) error {
	if len(args) != 2 {
		return fmt.Errorf("apps_deliver_reminder: expected 2 arguments, got %d", len(args))
	}
	if DeliverReminderHandler == nil {
		return fmt.Errorf("apps_deliver_reminder: no handler")
	}

	return DeliverReminderHandler(cast.ToUint(args[0]), cast.ToUint(args[1]))
}
