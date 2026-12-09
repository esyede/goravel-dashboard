package commands

import (
	"strconv"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"

	"goravel/app/services"
	"goravel/app/support"
)

type MailPreview struct {
}

func (r *MailPreview) Signature() string {
	return "mail:preview"
}

func (r *MailPreview) Description() string {
	return "Send a sample mail through the template engine and HTML mail layout"
}

func (r *MailPreview) Extend() command.Extend {
	return command.Extend{
		ArgsUsage: "{email}",
	}
}

func (r *MailPreview) Handle(ctx console.Context) error {
	to := ctx.Argument(0)
	if to == "" {
		to = "preview@saas.test"
	}

	err := services.NewMailService().SendNow("auth.magic_link", "en", to, map[string]string{
		"link":    support.Link("/login/magic/", "sample"),
		"minutes": strconv.Itoa(services.LinkMinutes()),
	})
	if err != nil {
		return err
	}

	ctx.Info("Sample mail sent to " + to)
	return nil
}
