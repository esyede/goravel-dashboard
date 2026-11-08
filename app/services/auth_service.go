package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

const (
	MagicLinkTTL       = 30 * time.Minute
	PurposeLogin       = "login"
	PurposeEmailChange = "email_change"
)

var (
	ErrInvalidLink  = errors.New("auth.invalid_link")
	ErrSuspended    = errors.New("auth.suspended")
	ErrSignupOff    = errors.New("auth.signup_disabled")
	ErrWrongBrowser = errors.New("auth.email_change.wrong_browser")
	ErrEmailTaken   = errors.New("auth.email_change.taken")
)

type AuthService struct {
}

func NewAuthService() *AuthService {
	return &AuthService{}
}

// RequestMagicLink stores a single-use login token and returns its raw value (D1, I5).
func (r *AuthService) RequestMagicLink(email string) (string, error) {
	email = NormalizeEmail(email)

	raw, hash, err := support.GenerateToken()
	if err != nil {
		return "", err
	}

	token := models.AuthToken{
		Email:     email,
		Purpose:   PurposeLogin,
		TokenHash: hash,
		ExpiresAt: carbon.NewDateTime(carbon.Now().AddMinutes(int(MagicLinkTTL.Minutes()))),
	}

	var user models.User
	if err := facades.Orm().Query().Where("email", email).FirstOrFail(&user); err == nil {
		token.UserID = &user.ID
	}

	if err := facades.Orm().Query().Create(&token); err != nil {
		return "", fmt.Errorf("create magic link token: %w", err)
	}

	return raw, nil
}

// ConsumeMagicLink marks the token used and auto-registers unknown emails (D2, I5, I6, I9).
func (r *AuthService) ConsumeMagicLink(raw string) (models.User, bool, error) {
	var token models.AuthToken

	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).FirstOrFail(&token); err != nil {
		return models.User{}, false, ErrInvalidLink
	}
	if token.UsedAt != nil || support.TokenExpired(token.ExpiresAt) || token.Purpose != PurposeLogin {
		return models.User{}, false, ErrInvalidLink
	}

	email := NormalizeEmail(token.Email)

	var user models.User
	isNew := false

	if err := facades.Orm().Query().Where("email", email).FirstOrFail(&user); err != nil {
		// D2 auto-register hook: closed signups refuse unknown emails (M9-1).
		if !NewSettingsService().Bool(nil, "auth.signup_enabled") {
			return models.User{}, false, ErrSignupOff
		}

		user = models.User{
			Email:           email,
			Locale:          "en",
			EmailVerifiedAt: carbon.NewDateTime(carbon.Now()),
			LastLoginAt:     carbon.NewDateTime(carbon.Now()),
		}
		if err := facades.Orm().Query().Create(&user); err != nil {
			return models.User{}, false, fmt.Errorf("auto-register user: %w", err)
		}
		if err := NewTeamService().EnsurePersonalTeam(&user); err != nil {
			return models.User{}, false, err
		}
		isNew = true
	} else if user.SuspendedAt != nil {
		return models.User{}, false, ErrSuspended
	}

	if !isNew {
		user.EmailVerifiedAt = carbon.NewDateTime(carbon.Now())
		user.LastLoginAt = carbon.NewDateTime(carbon.Now())
		if err := facades.Orm().Query().Save(&user); err != nil {
			return models.User{}, false, fmt.Errorf("update user on login: %w", err)
		}
	}

	now := carbon.NewDateTime(carbon.Now())
	token.UsedAt = now
	if err := facades.Orm().Query().Save(&token); err != nil {
		return models.User{}, false, fmt.Errorf("mark magic link used: %w", err)
	}

	return user, isNew, nil
}

// RequestEmailChange stores a single-use email_change token for the new address (I6, M5-1).
func (r *AuthService) RequestEmailChange(user *models.User, newEmail string) (string, error) {
	newEmail = NormalizeEmail(newEmail)

	raw, hash, err := support.GenerateToken()
	if err != nil {
		return "", err
	}

	token := models.AuthToken{
		UserID:    &user.ID,
		Email:     newEmail,
		Purpose:   PurposeEmailChange,
		TokenHash: hash,
		ExpiresAt: carbon.NewDateTime(carbon.Now().AddMinutes(int(MagicLinkTTL.Minutes()))),
	}
	if err := facades.Orm().Query().Create(&token); err != nil {
		return "", fmt.Errorf("create email change token: %w", err)
	}

	return raw, nil
}

// Purpose reports a raw token's purpose, empty when unknown (M5-1).
func (r *AuthService) Purpose(raw string) string {
	var token models.AuthToken
	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).FirstOrFail(&token); err != nil {
		return ""
	}

	return token.Purpose
}

// ConsumeEmailChange applies a confirmed address change for the session user (I6, M5-1).
func (r *AuthService) ConsumeEmailChange(raw string, actorID uint) (models.User, error) {
	var token models.AuthToken
	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).FirstOrFail(&token); err != nil {
		return models.User{}, ErrInvalidLink
	}
	if token.UsedAt != nil || support.TokenExpired(token.ExpiresAt) || token.Purpose != PurposeEmailChange {
		return models.User{}, ErrInvalidLink
	}

	// The link must be opened in the browser of the requesting session (M5-1).
	if actorID == 0 || token.UserID == nil || *token.UserID != actorID {
		return models.User{}, ErrWrongBrowser
	}

	var user models.User
	if err := facades.Orm().Query().Where("id", *token.UserID).FirstOrFail(&user); err != nil {
		return models.User{}, ErrInvalidLink
	}

	email := NormalizeEmail(token.Email)

	var taken models.User
	if err := facades.Orm().Query().Where("email", email).FirstOrFail(&taken); err == nil && taken.ID != user.ID {
		return models.User{}, ErrEmailTaken
	}

	user.Email = email
	user.EmailVerifiedAt = carbon.NewDateTime(carbon.Now())
	if err := facades.Orm().Query().Save(&user); err != nil {
		return models.User{}, fmt.Errorf("apply email change: %w", err)
	}

	notify(&user, "security.email_changed", map[string]string{"email": user.Email},
		map[string]any{"url": "/settings/profile"})

	token.UsedAt = carbon.NewDateTime(carbon.Now())
	if err := facades.Orm().Query().Save(&token); err != nil {
		return models.User{}, fmt.Errorf("mark email change used: %w", err)
	}

	return user, nil
}

// NormalizeEmail lowercases and trims an address (I6).
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
