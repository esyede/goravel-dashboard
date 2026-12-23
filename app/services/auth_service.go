package services

import (
	"errors"
	"fmt"
	"strings"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

const (
	PurposeLogin = "login"
	// PurposeSignup is the register form's link: the only one that makes
	// an account.
	PurposeSignup      = "signup"
	PurposeEmailChange = "email_change"
)

var (
	ErrInvalidLink  = errors.New("auth.invalid_link")
	ErrSuspended    = errors.New("auth.suspended")
	ErrSignupOff    = errors.New("auth.signup_disabled")
	ErrWrongBrowser = errors.New("auth.email_change.wrong_browser")
	ErrEmailTaken   = errors.New("auth.email_change.taken")
)

// LinkMinutes is how long a member login, signup or admin login link
// works (Login protection).
func LinkMinutes() int {
	return NewSettingsService().Int(nil, "login.link_minutes")
}

// EmailChangeMinutes is how long an email-change confirmation works
// (Login protection).
func EmailChangeMinutes() int {
	return NewSettingsService().Int(nil, "login.email_change_minutes")
}

// expiresIn is when a link made now for minutes stops working.
func expiresIn(minutes int) *carbon.DateTime {
	return carbon.NewDateTime(carbon.Now().AddMinutes(max(minutes, 1)))
}

type AuthService struct {
}

func NewAuthService() *AuthService {
	return &AuthService{}
}

// RequestMagicLink stores a single-use login token and returns its raw
// value (D1, I5). Only an existing account can use it.
func (r *AuthService) RequestMagicLink(email string) (string, error) {
	return r.storeLink(email, PurposeLogin, nil)
}

// RequestSignupLink stores a single-use link that makes the account of the
// register form, carrying the name typed there, and returns its raw value.
func (r *AuthService) RequestSignupLink(email, name string) (string, error) {
	name = strings.TrimSpace(name)

	return r.storeLink(email, PurposeSignup, &name)
}

func (r *AuthService) storeLink(email, purpose string, name *string) (string, error) {
	email = NormalizeEmail(email)

	raw, hash, err := support.GenerateToken()
	if err != nil {
		return "", err
	}

	token := models.AuthToken{
		Email:     email,
		Purpose:   purpose,
		Name:      name,
		TokenHash: hash,
		ExpiresAt: expiresIn(LinkMinutes()),
	}

	var user models.User
	if err := facades.Orm().Query().Where("email", email).First(&user); err != nil {
		return "", fmt.Errorf("find link account: %w", err)
	}
	if user.ID != 0 {
		token.UserID = &user.ID
	}

	if err := facades.Orm().Query().Create(&token); err != nil {
		return "", fmt.Errorf("create magic link token: %w", err)
	}

	return raw, nil
}

// ConsumeMagicLink uses a login or signup link and returns the account and
// whether it is new (I5, I6, I9). Only a signup link makes an account, with
// the register form's name, the terms accepted and locale; one whose
// address got an account in the meantime signs in to it.
func (r *AuthService) ConsumeMagicLink(raw, locale string) (models.User, bool, error) {
	return r.consumeMagicLink(raw, locale, false)
}

func (r *AuthService) consumeMagicLink(raw, locale string, retried bool) (models.User, bool, error) {
	var token models.AuthToken

	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).First(&token); err != nil {
		return models.User{}, false, fmt.Errorf("find sign-in link: %w", err)
	}
	if token.ID == 0 || token.UsedAt != nil || support.TokenExpired(token.ExpiresAt) || (token.Purpose != PurposeLogin && token.Purpose != PurposeSignup) {
		return models.User{}, false, ErrInvalidLink
	}

	email := NormalizeEmail(token.Email)

	var user models.User
	isNew := false
	exists := false
	signupEnabled := NewSettingsService().Bool(nil, "auth.signup_enabled")

	if !support.IsAllowedLocale(locale) {
		locale = "en"
	}
	// The claim and the account change commit together: a failure leaves
	// the link usable.
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		var accountID uint
		switch {
		case token.UserID != nil:
			accountID = *token.UserID
		case token.Purpose == PurposeSignup:
			var candidate models.User
			if err := tx.Where("email", email).First(&candidate); err != nil {
				return err
			}
			accountID = candidate.ID
		default:
			return ErrInvalidLink
		}
		if accountID != 0 {
			if err := tx.Where("id", accountID).LockForUpdate().First(&user); err != nil {
				return fmt.Errorf("lock sign-in account: %w", err)
			}
			if user.ID == 0 || NormalizeEmail(user.Email) != email {
				return ErrInvalidLink
			}
			exists = true
		}
		switch {
		case !exists && !signupEnabled:
			return ErrSignupOff
		case exists && user.SuspendedAt != nil:
			return ErrSuspended
		}
		if err := r.claim(tx, &token); err != nil {
			return err
		}
		now := carbon.NewDateTime(carbon.Now())
		if exists {
			user.EmailVerifiedAt, user.LastLoginAt = now, now
			// Only these columns: a full Save of this row could undo a
			// suspension or 2FA change made since it was read.
			if _, err := tx.Model(&models.User{}).Where("id", user.ID).Update(map[string]any{
				"email_verified_at": now, "last_login_at": now,
			}); err != nil {
				return fmt.Errorf("update user on login: %w", err)
			}
			return nil
		}
		name := ""
		if token.Name != nil {
			name = *token.Name
		}
		user = models.User{
			Email: email, Name: name, Locale: locale,
			TermsAcceptedAt: now, EmailVerifiedAt: now, LastLoginAt: now,
		}
		if err := tx.Create(&user); err != nil {
			return fmt.Errorf("register user: %w", err)
		}
		isNew = true
		_, err := createAutoTeamIn(tx, &user)
		return err
	})
	// A signup through another link for the same address made the account
	// since it was looked up: the rollback kept this link, which now signs
	// in to that account.
	if err != nil && !exists && support.UniqueViolation(err) && !retried {
		return r.consumeMagicLink(raw, locale, true)
	}
	if err != nil {
		return models.User{}, false, err
	}

	return user, isNew, nil
}

// claim marks a token used atomically: of two concurrent clicks only one wins (I5).
func (r *AuthService) claim(query orm.Query, token *models.AuthToken) error {
	now := carbon.NewDateTime(carbon.Now())
	result, err := query.Table("auth_tokens").
		Where("id = ? AND used_at IS NULL AND expires_at > ?", token.ID, now).
		Update("used_at", now)
	if err != nil {
		return fmt.Errorf("claim token: %w", err)
	}
	if result.RowsAffected == 0 {
		return ErrInvalidLink
	}

	token.UsedAt = now

	return nil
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
		ExpiresAt: expiresIn(EmailChangeMinutes()),
	}
	if err := facades.Orm().Query().Create(&token); err != nil {
		return "", fmt.Errorf("create email change token: %w", err)
	}

	return raw, nil
}

// PreviewMagicLink reports what a still-valid token would do, without
// using it: its purpose and the address it signs in as (or changes to).
// The link page shows this and asks for a click (POST) before consuming,
// so mail scanners cannot burn links and a link sent to someone else
// cannot sign them in silently.
func (r *AuthService) PreviewMagicLink(raw string) (purpose, email string, ok bool) {
	var token models.AuthToken
	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).FirstOrFail(&token); err != nil {
		return "", "", false
	}
	if token.UsedAt != nil || support.TokenExpired(token.ExpiresAt) {
		return "", "", false
	}

	return token.Purpose, token.Email, true
}

// Purpose reports a raw token's purpose, empty when unknown (M5-1).
func (r *AuthService) Purpose(raw string) string {
	var token models.AuthToken
	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).First(&token); err != nil {
		facades.Log().Error("find link purpose: " + err.Error())
	}

	return token.Purpose
}

// ConsumeEmailChange applies a confirmed address change for the session user (I6, M5-1).
func (r *AuthService) ConsumeEmailChange(raw string, actorID uint) (models.User, error) {
	var token models.AuthToken
	if err := facades.Orm().Query().Where("token_hash", support.HashToken(raw)).First(&token); err != nil {
		return models.User{}, fmt.Errorf("find email change link: %w", err)
	}
	if token.ID == 0 || token.UsedAt != nil || support.TokenExpired(token.ExpiresAt) || token.Purpose != PurposeEmailChange {
		return models.User{}, ErrInvalidLink
	}

	// The link must be opened in the browser of the requesting session (M5-1).
	if actorID == 0 || token.UserID == nil || *token.UserID != actorID {
		return models.User{}, ErrWrongBrowser
	}

	var user models.User

	email := NormalizeEmail(token.Email)

	var taken models.User
	if err := facades.Orm().Query().Where("email", email).FirstOrFail(&taken); err == nil && taken.ID != actorID {
		return models.User{}, ErrEmailTaken
	}

	var previous string
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		if err := tx.Where("id", actorID).LockForUpdate().First(&user); err != nil {
			return err
		}
		if user.ID == 0 || user.SuspendedAt != nil {
			return ErrInvalidLink
		}
		previous = user.Email
		user.Email = email
		user.EmailVerifiedAt = carbon.NewDateTime(carbon.Now())
		if err := r.claim(tx, &token); err != nil {
			return err
		}
		// Only these columns: a full-row save would write back the whole
		// row as read above, undoing a suspension or a 2FA change made
		// meanwhile.
		if _, err := tx.Model(&models.User{}).Where("id", user.ID).
			Update(map[string]any{"email": user.Email, "email_verified_at": user.EmailVerifiedAt}); err != nil {
			return fmt.Errorf("apply email change: %w", err)
		}
		return revokePendingAuthLinks(tx, user.ID)
	})
	// Another account took the address since the check; the rollback
	// keeps the link.
	if support.UniqueViolation(err) {
		return models.User{}, ErrEmailTaken
	}
	if err != nil {
		return models.User{}, err
	}

	// The old address hears about it, so a hijacked session cannot move the
	// account silently.
	if previous != "" && previous != email {
		if err := NewMailService().Send("auth.email_changed", user.Locale, previous, map[string]string{"email": email}); err != nil {
			facades.Log().Error(fmt.Sprintf("send email changed mail: %v", err))
		}
	}

	notify(&user, "security.email_changed", map[string]string{"email": user.Email},
		map[string]any{"url": "/settings/profile"})

	return user, nil
}

// NormalizeEmail lowercases and trims an address (I6).
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func revokePendingAuthLinks(tx orm.Query, userID uint) error {
	_, err := tx.Where("user_id", userID).WhereNull("used_at").Delete(&models.AuthToken{})
	return err
}
