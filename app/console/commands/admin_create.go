package commands

import (
	"errors"
	"strings"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
)

type AdminCreate struct {
}

func (r *AdminCreate) Signature() string {
	return "admin:create"
}

func (r *AdminCreate) Description() string {
	return "Create an admin account (admins are never self-registered, D8)"
}

func (r *AdminCreate) Extend() command.Extend {
	return command.Extend{
		ArgsUsage: "{email} {name}",
	}
}

func (r *AdminCreate) Handle(ctx console.Context) error {
	email := strings.ToLower(strings.TrimSpace(ctx.Argument(0)))
	name := strings.TrimSpace(ctx.Argument(1))
	if email == "" || name == "" {
		return errors.New("usage: admin:create {email} {name}")
	}

	var existing models.Admin
	if err := facades.Orm().Query().Where("email", email).FirstOrFail(&existing); err == nil {
		return errors.New("admin already exists: " + email)
	}

	admin := models.Admin{Name: name, Email: email, Locale: "en"}
	if err := facades.Orm().Query().Create(&admin); err != nil {
		return err
	}

	ctx.Info("Admin created: " + email)
	return nil
}
