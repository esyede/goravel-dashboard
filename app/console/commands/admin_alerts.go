package commands

import (
	"strings"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"

	"goravel/app/services"
)

// AdminAlerts mails the admins about failing jobs, a stuck queue and
// refused payments. Scheduled every five minutes.
type AdminAlerts struct{}

func (r *AdminAlerts) Signature() string {
	return "admin:alerts"
}

func (r *AdminAlerts) Description() string {
	return "Mail the admins about failing jobs, a stuck queue and refused payments"
}

func (r *AdminAlerts) Extend() command.Extend {
	return command.Extend{}
}

func (r *AdminAlerts) Handle(ctx console.Context) error {
	raised, err := services.NewAdminAlertService().Check()
	if err != nil {
		ctx.Error(err.Error())
		return err
	}
	if len(raised) > 0 {
		ctx.Info("alerts sent: " + strings.Join(raised, ", "))
	}

	return nil
}
