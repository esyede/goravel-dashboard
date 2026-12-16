package commands

import (
	"errors"
	"strings"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/facades"

	"github.com/goravel/framework/contracts/database/orm"
	"goravel/app/models"
	"goravel/app/services"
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
		Flags:     []command.Flag{&command.StringFlag{Name: "role", Value: "platform", Usage: "platform, kyc, billing, or backup"}},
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

	role := ctx.Option("role")
	if !models.ValidAdminAccessRole(role) {
		return errors.New("role must be platform, kyc, billing, or backup")
	}
	admin := models.Admin{Name: name, Email: email, Locale: "en", AccessRole: role}
	if err := facades.Orm().Query().Create(&admin); err != nil {
		return err
	}

	services.LogOperatorAccessChange("admin.operator_created", admin.ID, role)
	ctx.Info("Admin created: " + email)
	return nil
}

type AdminRole struct{}

func (*AdminRole) Signature() string      { return "admin:role" }
func (*AdminRole) Description() string    { return "Set the access role of a platform operator" }
func (*AdminRole) Extend() command.Extend { return command.Extend{ArgsUsage: "{email} {role}"} }

func (*AdminRole) Handle(ctx console.Context) error {
	email, role := strings.ToLower(strings.TrimSpace(ctx.Argument(0))), ctx.Argument(1)
	if !models.ValidAdminAccessRole(role) {
		return errors.New("role must be platform, kyc, billing, or backup")
	}
	var admin models.Admin
	if err := facades.Orm().Query().Where("email", email).FirstOrFail(&admin); err != nil {
		return err
	}
	if admin.AccessRole != role {
		if err := facades.Orm().Transaction(func(tx orm.Query) error {
			if _, err := tx.Model(&models.Admin{}).Where("id", admin.ID).Update("access_role", role); err != nil {
				return err
			}
			_, err := tx.Where("admin_id", admin.ID).Delete(&models.AdminMcpToken{})
			return err
		}); err != nil {
			return err
		}
		services.LogOperatorAccessChange("admin.operator_role_changed", admin.ID, role)
	}
	ctx.Info("Admin role set to " + role)
	return nil
}
