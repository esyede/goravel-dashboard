package services

import (
	"errors"
	"fmt"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

var (
	ErrAdminInvalidLink = errors.New("admin.invalid_link")
	ErrAdminSuspended   = errors.New("admin.suspended")
)

type AdminAuthService struct {
}

func NewAdminAuthService() *AdminAuthService {
	return &AdminAuthService{}
}

// RequestMagicLink stores a single-use admin login token and returns its raw value (D1, I5, M6-2).
//
// Only an existing admin gets a link: an empty raw value means nothing is
// sent, so the admin form cannot be used to mail arbitrary addresses. The
// response is the same either way.
func (r *AdminAuthService) RequestMagicLink(email string) (string, error) {
	email = NormalizeEmail(email)

	var admin models.Admin
	if err := facades.Orm().Query().Where("email", email).FirstOrFail(&admin); err != nil {
		return "", nil
	}

	raw, hash, err := support.GenerateToken()
	if err != nil {
		return "", err
	}

	token := models.AdminAuthToken{
		Email:     email,
		TokenHash: hash,
		ExpiresAt: carbon.NewDateTime(carbon.Now().AddMinutes(int(MagicLinkTTL.Minutes()))),
		AdminID:   &admin.ID,
	}

	if err := facades.Orm().Query().Create(&token); err != nil {
		return "", fmt.Errorf("create admin magic link token: %w", err)
	}

	return raw, nil
}

// ConsumeMagicLink marks the token used and returns the admin (D1, I5, I9, M6-2).
// Admins are never auto-registered (D8): unknown emails are refused at consume.
// PreviewMagicLink returns the address a still-valid admin link signs in
// as, without using it (see AuthService.PreviewMagicLink).
func (r *AdminAuthService) PreviewMagicLink(raw string) (string, bool) {
	var token models.AdminAuthToken
	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).FirstOrFail(&token); err != nil {
		return "", false
	}
	if token.UsedAt != nil || support.TokenExpired(token.ExpiresAt) || token.AdminID == nil {
		return "", false
	}

	return token.Email, true
}

func (r *AdminAuthService) ConsumeMagicLink(raw string) (models.Admin, error) {
	var token models.AdminAuthToken

	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).FirstOrFail(&token); err != nil {
		return models.Admin{}, ErrAdminInvalidLink
	}
	if token.UsedAt != nil || support.TokenExpired(token.ExpiresAt) {
		return models.Admin{}, ErrAdminInvalidLink
	}

	var admin models.Admin
	if token.AdminID == nil {
		return models.Admin{}, ErrAdminInvalidLink
	}
	if err := facades.Orm().Query().Where("id", *token.AdminID).FirstOrFail(&admin); err != nil {
		return models.Admin{}, ErrAdminInvalidLink
	}
	if admin.SuspendedAt != nil {
		return models.Admin{}, ErrAdminSuspended
	}

	// Claim atomically: of two concurrent clicks only one logs in (I5).
	result, err := facades.Orm().Query().Table("admin_auth_tokens").
		Where("id = ? AND used_at IS NULL", token.ID).
		Update("used_at", carbon.NewDateTime(carbon.Now()))
	if err != nil {
		return models.Admin{}, fmt.Errorf("mark admin magic link used: %w", err)
	}
	if result.RowsAffected == 0 {
		return models.Admin{}, ErrAdminInvalidLink
	}

	// Only these columns: a full-row save would write back the whole row as
	// read above, undoing a suspension or role change made meanwhile.
	admin.EmailVerifiedAt = carbon.NewDateTime(carbon.Now())
	admin.LastLoginAt = carbon.NewDateTime(carbon.Now())
	if _, err := facades.Orm().Query().Model(&models.Admin{}).Where("id", admin.ID).
		Update(map[string]any{"email_verified_at": admin.EmailVerifiedAt, "last_login_at": admin.LastLoginAt}); err != nil {
		return models.Admin{}, fmt.Errorf("update admin on login: %w", err)
	}

	return admin, nil
}
