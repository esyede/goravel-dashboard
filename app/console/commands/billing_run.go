package commands

import (
	"fmt"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"

	"goravel/app/services"
)

// BillingRun is the billing heartbeat (D25): renewal invoices, reminders,
// overdue invoices and ended plans. Every step is idempotent; scheduled
// every five minutes; does nothing while the billing feature is off.
type BillingRun struct{}

func (r *BillingRun) Signature() string {
	return "billing:run"
}

func (r *BillingRun) Description() string {
	return "Check open payments, issue renewal invoices, send reminders and close overdue invoices"
}

func (r *BillingRun) Extend() command.Extend {
	return command.Extend{}
}

func (r *BillingRun) Handle(ctx console.Context) error {
	result := services.NewBillingService().Run()
	if result != (services.BillingRunResult{}) {
		ctx.Info(fmt.Sprintf("payments checked %d, renewals %d, reminders %d, expired %d, ended %d", result.Checked, result.Renewals, result.Reminders, result.Expired, result.Ended))
	}

	return nil
}
