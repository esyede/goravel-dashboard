package services

import (
	"errors"
	"fmt"
	"strings"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
)

var (
	ErrAdminEmailTaken     = errors.New("admin.admins.email_taken")
	ErrAdminSelfDeactivate = errors.New("admin.admins.self_deactivate")
	ErrAdminLastActive     = errors.New("admin.admins.last_active")
)

type AdminService struct {
}

func NewAdminService() *AdminService {
	return &AdminService{}
}

// Create registers a panel-created admin (D8); first login uses the magic link.
func (r *AdminService) Create(name, email string) (*models.Admin, error) {
	email = NormalizeEmail(email)

	var existing models.Admin
	if err := facades.Orm().Query().Where("email", email).FirstOrFail(&existing); err == nil {
		return nil, ErrAdminEmailTaken
	}

	admin := models.Admin{Name: strings.TrimSpace(name), Email: email, Locale: "en"}
	if err := facades.Orm().Query().Create(&admin); err != nil {
		return nil, fmt.Errorf("create admin: %w", err)
	}

	return &admin, nil
}

// Update edits the admin's name and email.
func (r *AdminService) Update(admin *models.Admin, name, email string) error {
	email = NormalizeEmail(email)

	var existing models.Admin
	if err := facades.Orm().Query().Where("email", email).Where("id <> ?", admin.ID).FirstOrFail(&existing); err == nil {
		return ErrAdminEmailTaken
	}

	admin.Name = strings.TrimSpace(name)
	admin.Email = email
	if err := facades.Orm().Query().Save(admin); err != nil {
		return fmt.Errorf("update admin: %w", err)
	}

	return nil
}

// Deactivate suspends the admin (I9) with the M9-3 guard rails.
func (r *AdminService) Deactivate(actor, target *models.Admin) error {
	if target.SuspendedAt != nil {
		return nil
	}

	active, err := facades.Orm().Query().Model(&models.Admin{}).WhereNull("suspended_at").Count()
	if err != nil {
		return fmt.Errorf("count active admins: %w", err)
	}
	if active <= 1 {
		return ErrAdminLastActive
	}
	if actor.ID == target.ID {
		return ErrAdminSelfDeactivate
	}

	target.SuspendedAt = carbon.NewDateTime(carbon.Now())
	if err := facades.Orm().Query().Save(target); err != nil {
		return fmt.Errorf("deactivate admin: %w", err)
	}

	if _, err := facades.Orm().Query().Where("admin_id", target.ID).WhereNull("used_at").Delete(&models.AdminAuthToken{}); err != nil {
		return fmt.Errorf("revoke admin tokens on deactivate: %w", err)
	}

	return nil
}

// Reactivate clears the suspension (inverse of Deactivate, M9-3 edit).
func (r *AdminService) Reactivate(target *models.Admin) {
	if target.SuspendedAt == nil {
		return
	}

	target.SuspendedAt = nil
	if err := facades.Orm().Query().Save(target); err != nil {
		facades.Log().Error(fmt.Sprintf("reactivate admin: %v", err))
	}
}
